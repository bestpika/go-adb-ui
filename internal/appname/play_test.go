package appname

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/store"
)

type playTransport func(*http.Request) (*http.Response, error)

func (f playTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func playResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

const playBody = `<script type="application/ld+json">{"@type":"SoftwareApplication","name":"測試名稱"}</script>`

func TestPlayFailureBackoff(t *testing.T) {
	for _, kind := range []string{"network", "http", "parse", "oversize", "missing", "retry"} {
		t.Run(kind, func(t *testing.T) {
			now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
			calls := 0
			p := &Play{now: func() time.Time { return now }, Client: &http.Client{Transport: playTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "play.google.com" || r.URL.Query().Get("hl") != "zh_TW" || r.URL.Query().Get("gl") != "TW" {
					t.Fatal(r.URL)
				}
				switch kind {
				case "network":
					return nil, fmt.Errorf("無網路")
				case "http":
					return playResponse(500, ""), nil
				case "parse":
					return playResponse(200, "<title>錯誤</title>"), nil
				case "oversize":
					return playResponse(200, strings.Repeat("x", (2<<20)+1)), nil
				case "missing":
					return playResponse(404, ""), nil
				default:
					r := playResponse(429, "")
					r.Header.Set("Retry-After", "300")
					return r, nil
				}
			})}}
			p.Consent(true)
			if _, e := p.Lookup(context.Background(), "org.test"); e == nil {
				t.Fatal("未回報失敗")
			}
			if _, e := p.Lookup(context.Background(), "org.test"); e == nil || calls != 1 {
				t.Fatal(calls, e)
			}
			delay := time.Minute
			if kind == "missing" {
				delay = 24 * time.Hour
			}
			if kind == "retry" {
				delay = 5 * time.Minute
			}
			now = now.Add(delay)
			p.Lookup(context.Background(), "org.test")
			if calls != 2 || p.cache["org.test"].Failures != 2 {
				t.Fatal(calls, p.cache)
			}
			if kind != "missing" && kind != "retry" && p.cache["org.test"].Until.Sub(now) != 2*time.Minute {
				t.Fatal(p.cache)
			}
		})
	}
}
func TestPlayPersistentCacheClearAndConsent(t *testing.T) {
	ctx := context.Background()
	db, e := store.Open(filepath.Join(t.TempDir(), "history.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	now := time.Now()
	calls := 0
	client := &http.Client{Transport: playTransport(func(*http.Request) (*http.Response, error) { calls++; return playResponse(200, playBody), nil })}
	p := &Play{Storage: db, Client: client, now: func() time.Time { return now }}
	p.Consent(true)
	if n, e := p.Lookup(ctx, "org.test"); e != nil || n != "測試名稱" {
		t.Fatal(n, e)
	}
	q := &Play{Storage: db, Client: client, now: func() time.Time { return now }}
	if _, e := q.Lookup(ctx, "org.test"); e == nil || calls != 1 {
		t.Fatal(calls, e)
	}
	q.Consent(true)
	if n, e := q.Lookup(ctx, "org.test"); e != nil || n != "測試名稱" || calls != 1 {
		t.Fatal(n, e, calls)
	}
	q.Consent(false)
	if _, e := q.Lookup(ctx, "org.other"); e == nil || calls != 1 {
		t.Fatal(e, calls)
	}
	if e := q.Clear(ctx); e != nil {
		t.Fatal(e)
	}
	r := &Play{Storage: db, Client: client}
	r.Consent(true)
	r.Lookup(ctx, "org.test")
	if calls != 2 {
		t.Fatal(calls)
	}
}
func TestPlayClearDuringRequest(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	p := &Play{Client: &http.Client{Transport: playTransport(func(*http.Request) (*http.Response, error) {
		close(entered)
		<-release
		return playResponse(200, playBody), nil
	})}}
	p.Consent(true)
	go func() { _, e := p.Lookup(context.Background(), "org.test"); done <- e }()
	<-entered
	if e := p.Clear(context.Background()); e != nil {
		t.Fatal(e)
	}
	close(release)
	if e := <-done; e == nil || len(p.cache) != 0 {
		t.Fatal(e, p.cache)
	}
}
func TestPlayCancellationAndRedirectRevocation(t *testing.T) {
	for _, kind := range []string{"cancel", "external", "revoke", "loop"} {
		t.Run(kind, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			calls := 0
			p := &Play{}
			p.Consent(true)
			p.Client = &http.Client{Transport: playTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if kind == "cancel" {
					cancel()
					return nil, ctx.Err()
				}
				resp := playResponse(302, "")
				location := "https://play.google.com/store/apps/details?id=org.test"
				if kind == "external" {
					location = "https://example.com/"
				}
				if kind == "revoke" {
					p.Consent(false)
				}
				resp.Header.Set("Location", location)
				return resp, nil
			})}
			if _, e := p.Lookup(ctx, "org.test"); e == nil {
				t.Fatal("應拒絕")
			}
			if kind == "loop" {
				if calls != 4 {
					t.Fatal(calls)
				}
			} else if calls != 1 {
				t.Fatal(calls)
			}
			if kind == "cancel" && len(p.cache) != 0 {
				t.Fatal(p.cache)
			}
		})
	}
}
func TestPlayRetryDelayAndFutureCache(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	for value, want := range map[string]time.Duration{"-1": 0, "invalid": 0, "999999999": 24 * time.Hour, now.Add(5 * time.Minute).Format(http.TimeFormat): 5 * time.Minute, now.Add(-time.Minute).Format(http.TimeFormat): 0} {
		if got := retryDelay(value, now); got != want {
			t.Fatal(value, got, want)
		}
	}
	p := &Play{loaded: true, cache: map[string]playCache{"org.test": {At: now.Add(time.Hour), Until: now.Add(2 * time.Hour), Name: "舊值"}}, now: func() time.Time { return now }, Client: &http.Client{Transport: playTransport(func(*http.Request) (*http.Response, error) {
		t.Fatal("不可送請求")
		return nil, errors.New("禁止")
	})}}
	p.Consent(true)
	if _, e := p.Lookup(context.Background(), "org.test"); e == nil {
		t.Fatal("時間倒退未拒絕")
	}
}

func TestPlayNegativeCacheSurvivesReopen(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "history.db")
	db, e := store.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	calls := 0
	client := &http.Client{Transport: playTransport(func(*http.Request) (*http.Response, error) { calls++; return playResponse(503, ""), nil })}
	p := &Play{Storage: db, Client: client, now: func() time.Time { return now }}
	p.Consent(true)
	p.Lookup(ctx, "org.test")
	db.Close()
	db, e = store.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	q := &Play{Storage: db, Client: client, now: func() time.Time { return now }}
	q.Consent(true)
	if _, e := q.Lookup(ctx, "org.test"); e == nil || calls != 1 {
		t.Fatal(e, calls)
	}
	now = now.Add(time.Minute)
	q.Lookup(ctx, "org.test")
	if calls != 2 || q.cache["org.test"].Until.Sub(now) != 2*time.Minute {
		t.Fatal(calls, q.cache)
	}
	if e := db.Put(ctx, "play-cache", "zh-TW", playState{Format: 99}); e != nil {
		t.Fatal(e)
	}
	r := &Play{Storage: db, Client: client}
	r.Consent(true)
	if _, e := r.Lookup(ctx, "org.test"); e == nil || calls != 2 {
		t.Fatal(e, calls)
	}
	if e := r.Clear(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e := r.Lookup(ctx, "org.test"); e == nil || calls != 3 {
		t.Fatal(e, calls)
	}
}

func TestPlayBoundedCacheAndThrottle(t *testing.T) {
	now := time.Now()
	calls := 0
	p := &Play{loaded: true, cache: map[string]playCache{}, now: func() time.Time { return now }, Client: &http.Client{Transport: playTransport(func(*http.Request) (*http.Response, error) { calls++; return playResponse(200, playBody), nil })}}
	for i := range 256 {
		p.cache[fmt.Sprintf("org.test%d", i)] = playCache{Name: "既有", At: now.Add(-time.Duration(i+1) * time.Hour), Until: now.Add(-time.Duration(i) * time.Hour)}
	}
	p.Consent(true)
	if _, e := p.Lookup(context.Background(), "org.new"); e != nil {
		t.Fatal(e)
	}
	if len(p.cache) != 256 || p.cache["org.test255"].Name != "" {
		t.Fatal(len(p.cache))
	}
	if _, e := p.Lookup(context.Background(), "org.other"); e == nil || calls != 1 {
		t.Fatal(e, calls)
	}
	now = now.Add(2 * time.Second)
	if _, e := p.Lookup(context.Background(), "org.other"); e != nil || calls != 2 {
		t.Fatal(e, calls)
	}
}
