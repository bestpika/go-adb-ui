package appname

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"golang.org/x/net/html"
)

type playCache struct {
	Name     string
	At       time.Time
	Err      string
	Until    time.Time
	Failures int
}
type playState struct {
	Format  int
	Entries map[string]playCache
}
type Play struct {
	mu         sync.Mutex
	consent    atomic.Bool
	last       time.Time
	cache      map[string]playCache
	Client     *http.Client
	Storage    Cache
	loaded     bool
	busy       bool
	generation uint64
	now        func() time.Time
}

func (p *Play) Consent(v bool) { p.consent.Store(v) }
func (p *Play) clock() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}
func (p *Play) Clear(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.generation++
	p.cache = map[string]playCache{}
	p.loaded = true
	return p.persist(ctx)
}
func (p *Play) persist(ctx context.Context) error {
	if p.Storage == nil {
		return nil
	}
	return p.Storage.Put(ctx, "play-cache", "zh-TW", playState{Format: 1, Entries: p.cache})
}
func (p *Play) load(ctx context.Context) error {
	if p.loaded {
		return nil
	}
	s := playState{}
	if p.Storage != nil {
		e := p.Storage.Get(ctx, "play-cache", "zh-TW", &s)
		if e != nil && !errors.Is(e, sql.ErrNoRows) {
			return fmt.Errorf("商店名稱快取讀取失敗：%w", e)
		}
		if e == nil {
			if s.Format != 1 || len(s.Entries) > 256 {
				return fmt.Errorf("商店名稱快取格式無效")
			}
			for pkg, v := range s.Entries {
				if !adb.Package(pkg) || v.At.IsZero() || !v.Until.After(v.At) || v.Until.Sub(v.At) > 24*time.Hour || len(v.Name) > 4096 || len(v.Err) > 4096 || v.Failures < 0 || v.Failures > 16 || (v.Name == "") == (v.Err == "") {
					return fmt.Errorf("商店名稱快取內容無效")
				}
			}
		}
	}
	p.cache, p.loaded = s.Entries, true
	return nil
}
func (p *Play) Lookup(ctx context.Context, pkg string) (string, error) {
	if !adb.Package(pkg) {
		return "", fmt.Errorf("套件名稱無效")
	}
	p.mu.Lock()
	if !p.consent.Load() {
		p.mu.Unlock()
		return "", fmt.Errorf("尚未同意傳送套件名稱給 Google")
	}
	if e := p.load(ctx); e != nil {
		p.mu.Unlock()
		return "", e
	}
	now := p.clock()
	v, ok := p.cache[pkg]
	if ok && now.Before(v.At) {
		p.mu.Unlock()
		return "", fmt.Errorf("系統時間早於名稱快取，暫停查詢")
	}
	if ok && now.Before(v.Until) {
		p.mu.Unlock()
		if v.Err != "" {
			return "", fmt.Errorf("%s", v.Err)
		}
		return v.Name, nil
	}
	if p.busy || (!p.last.IsZero() && now.Sub(p.last) < 2*time.Second) {
		p.mu.Unlock()
		return "", fmt.Errorf("請稍後再查詢")
	}
	p.last, p.busy = now, true
	generation := p.generation
	p.mu.Unlock()
	defer func() { p.mu.Lock(); p.busy = false; p.mu.Unlock() }()
	name, e, retry := p.request(ctx, pkg)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if generation != p.generation {
		return "", fmt.Errorf("名稱快取已清除，忽略較早的查詢結果")
	}
	entry := playCache{Name: name, At: p.clock()}
	entry.Until = entry.At.Add(24 * time.Hour)
	if e != nil {
		entry.Name, entry.Err = "", e.Error()
		entry.Failures = min(v.Failures+1, 16)
		delay := min(time.Minute*time.Duration(1<<min(entry.Failures-1, 6)), time.Hour)
		entry.Until = entry.At.Add(max(delay, retry))
	}
	if p.cache == nil {
		p.cache = map[string]playCache{}
	}
	if _, exists := p.cache[pkg]; !exists && len(p.cache) >= 256 {
		oldest := ""
		for key, item := range p.cache {
			if oldest == "" || item.At.Before(p.cache[oldest].At) {
				oldest = key
			}
		}
		delete(p.cache, oldest)
	}
	p.cache[pkg] = entry
	if saveErr := p.persist(ctx); saveErr != nil {
		return name, fmt.Errorf("名稱查詢結果未能保存：%w", saveErr)
	}
	return name, e
}
func (p *Play) request(ctx context.Context, pkg string) (string, error, time.Duration) {
	// Consent is checked while dispatching; an already dispatched request cannot be recalled.
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	u := "https://play.google.com/store/apps/details?id=" + url.QueryEscape(pkg) + "&hl=zh_TW&gl=TW"
	req, e := http.NewRequestWithContext(ctx, "GET", u, nil)
	if e != nil {
		return "", e, 0
	}
	client := &http.Client{Timeout: 10 * time.Second}
	if p.Client != nil {
		copy := *p.Client
		client = &copy
	}
	client.CheckRedirect = func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || r.URL.Scheme != "https" || r.URL.Host != "play.google.com" || r.URL.User != nil || r.URL.Path != "/store/apps/details" || r.URL.Query().Get("id") != pkg {
			return fmt.Errorf("拒絕非商店重新導向")
		}
		return nil
	}
	// Check at transport dispatch, including redirects, without blocking consent revocation.
	transport := client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	client.Transport = consentTransport{allowed: &p.consent, next: transport}
	resp, e := client.Do(req)
	if e != nil {
		return "", fmt.Errorf("商店網路查詢失敗"), 0
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		retry := time.Duration(0)
		if resp.StatusCode == 404 {
			retry = 24 * time.Hour
		}
		if resp.StatusCode == 429 || resp.StatusCode == 503 {
			retry = retryDelay(resp.Header.Get("Retry-After"), p.clock())
		}
		return "", fmt.Errorf("商店回應 %d", resp.StatusCode), retry
	}
	body, e := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if e != nil {
		return "", fmt.Errorf("商店回應讀取失敗"), 0
	}
	if len(body) > 2<<20 {
		return "", fmt.Errorf("商店回應過大"), 0
	}
	name, e := playTitle(string(body), pkg)
	return name, e, 0
}

func retryDelay(value string, now time.Time) time.Duration {
	if seconds, e := strconv.ParseInt(value, 10, 64); e == nil && seconds >= 0 {
		return time.Duration(min(seconds, 86400)) * time.Second
	}
	if at, e := http.ParseTime(value); e == nil {
		return min(max(at.Sub(now), 0), 24*time.Hour)
	}
	return 0
}

type consentTransport struct {
	allowed *atomic.Bool
	next    http.RoundTripper
}

func (t consentTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if !t.allowed.Load() {
		return nil, fmt.Errorf("名稱查詢同意已撤回")
	}
	return t.next.RoundTrip(r)
}
func PlayTitle(body string) (string, error) {
	return playTitle(body, "")
}
func playTitle(body, pkg string) (string, error) {
	z := html.NewTokenizer(strings.NewReader(body))
	structuredName, metaName, canonical := "", "", ""
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		if kind != html.StartTagToken {
			continue
		}
		token := z.Token()
		attrs := map[string]string{}
		for _, a := range token.Attr {
			attrs[a.Key] = a.Val
		}
		if token.Data == "form" && (strings.Contains(attrs["action"], "/sorry/") || strings.Contains(attrs["id"], "captcha")) {
			return "", fmt.Errorf("商店回傳驗證頁，不採用名稱")
		}
		if token.Data == "link" && attrs["rel"] == "canonical" {
			canonical = attrs["href"]
		}
		if token.Data == "meta" && attrs["property"] == "og:title" {
			metaName = attrs["content"]
		}
		if token.Data != "script" {
			continue
		}
		structured := false
		for _, a := range token.Attr {
			if a.Key == "type" && a.Val == "application/ld+json" {
				structured = true
			}
		}
		if !structured {
			continue
		}
		if z.Next() != html.TextToken {
			continue
		}
		var data any
		if json.Unmarshal(z.Text(), &data) != nil {
			continue
		}
		if n := softwareName(data); n != "" {
			structuredName = n
		}
	}
	if structuredName != "" {
		return structuredName, nil
	}
	if u, err := url.Parse(canonical); err == nil && u.Scheme == "https" && u.Host == "play.google.com" && u.User == nil && u.Path == "/store/apps/details" && adb.Package(u.Query().Get("id")) && (pkg == "" || u.Query().Get("id") == pkg) {
		for _, suffix := range []string{" - Apps on Google Play", " - Google Play 應用程式", " - Google Play"} {
			metaName = strings.TrimSuffix(metaName, suffix)
		}
		metaName = strings.TrimSpace(metaName)
		if metaName != "" && catalog.Text(metaName) && metaName != "Google Play" && metaName != "Apps on Google Play" {
			return metaName, nil
		}
	}
	return "", fmt.Errorf("商店結構化名稱不可用")
}
func softwareName(v any) string {
	switch x := v.(type) {
	case []any:
		for _, v := range x {
			if n := softwareName(v); n != "" {
				return n
			}
		}
	case map[string]any:
		if x["@type"] == "SoftwareApplication" {
			if n, ok := x["name"].(string); ok && strings.TrimSpace(n) != "" && catalog.Text(n) {
				return n
			}
		}
		if graph, ok := x["@graph"]; ok {
			return softwareName(graph)
		}
	}
	return ""
}
