package githubsync

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

type Config struct{ Repo, File string }

func (c Config) Valid() bool {
	parts := strings.Split(c.Repo, "/")
	if len(parts) != 2 {
		return false
	}
	r := regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
	if !r.MatchString(parts[0]) || !r.MatchString(parts[1]) || strings.ContainsAny(c.File, "\\\r\n\x00?#") || len(c.File) > 512 || strings.HasPrefix(c.File, "/") || c.File == "" {
		return false
	}
	for _, p := range strings.Split(c.File, "/") {
		if p == "" || p == "." || p == ".." {
			return false
		}
	}
	return true
}

type Client struct {
	HTTP interface {
		Do(*http.Request) (*http.Response, error)
	}
	Token string
}
type Snapshot struct {
	Branch, SHA string
	Exists      bool
	Document    catalog.Document
}

func (c Client) request(ctx context.Context, method, path string, body any, out any, limit int64) error {
	if len(c.Token) == 0 || len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n\x00") {
		return fmt.Errorf("GitHub PAT 尚未設定或格式無效")
	}
	var data []byte
	var e error
	if body != nil {
		data, e = json.Marshal(body)
		if e != nil {
			return fmt.Errorf("GitHub 請求格式無效")
		}
	}
	req, e := http.NewRequestWithContext(ctx, method, "https://api.github.com"+path, bytes.NewReader(data))
	if e != nil {
		return fmt.Errorf("GitHub 請求無效")
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "GoAdbUI")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	h := c.HTTP
	if h == nil {
		h = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return fmt.Errorf("不允許 GitHub 重新導向") }}
	}
	res, e := h.Do(req)
	if e != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("GitHub 連線失敗；未變更本機對照")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return StatusError(res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil || int64(len(b)) > limit {
		return fmt.Errorf("GitHub 回應無效或超過上限")
	}
	if out != nil && json.Unmarshal(b, out) != nil {
		return fmt.Errorf("GitHub 回應格式無效")
	}
	return nil
}

type StatusError int

func (e StatusError) Error() string {
	switch int(e) {
	case 401:
		return "GitHub PAT 無效或過期"
	case 403, 429:
		return "GitHub 權限不足或受到限流"
	case 404:
		return "GitHub 找不到指定資源或無權讀取"
	case 409, 422:
		return "GitHub 內容已變更或更新遭拒，請重新同步"
	}
	return "GitHub 請求失敗"
}
func repoPath(c Config) string { return "/repos/" + c.Repo }
func filePath(c Config) string {
	parts := strings.Split(c.File, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return repoPath(c) + "/contents/" + strings.Join(parts, "/")
}
func (c Client) Read(ctx context.Context, cfg Config) (Snapshot, error) {
	s := Snapshot{Document: catalog.Document{Format: 1}}
	if !cfg.Valid() {
		return s, fmt.Errorf("請填 owner/repo 及安全的相對檔名")
	}
	var meta struct {
		DefaultBranch string `json:"default_branch"`
	}
	if e := c.request(ctx, "GET", repoPath(cfg), nil, &meta, 65536); e != nil {
		return s, e
	}
	if meta.DefaultBranch == "" || len(meta.DefaultBranch) > 256 {
		return s, fmt.Errorf("GitHub 預設分支無效")
	}
	s.Branch = meta.DefaultBranch
	// Verify the branch independently; a missing repository/branch is not an empty file.
	var branch json.RawMessage
	if e := c.request(ctx, "GET", repoPath(cfg)+"/branches/"+url.PathEscape(s.Branch), nil, &branch, 65536); e != nil {
		return s, e
	}
	var f struct {
		Type, SHA, Encoding, Content string
		Size                         int64
	}
	e := c.request(ctx, "GET", filePath(cfg)+"?ref="+url.QueryEscape(s.Branch), nil, &f, 12<<20)
	if e == StatusError(404) {
		return s, nil
	}
	if e != nil {
		return s, e
	}
	if f.Type != "file" || f.Encoding != "base64" || f.Size > catalog.MaxBytes || f.Size < 0 || f.SHA == "" {
		return s, fmt.Errorf("GitHub 對照檔不是支援的有界 JSON 檔案")
	}
	b, e := base64.StdEncoding.DecodeString(strings.ReplaceAll(f.Content, "\n", ""))
	if e != nil || int64(len(b)) != f.Size {
		return s, fmt.Errorf("GitHub 對照檔內容不完整")
	}
	s.Document, e = catalog.Parse(b)
	s.Exists = true
	s.SHA = f.SHA
	return s, e
}
func (c Client) Write(ctx context.Context, cfg Config, s Snapshot, d catalog.Document) error {
	if !cfg.Valid() || s.Branch == "" || s.Exists && s.SHA == "" {
		return fmt.Errorf("GitHub 上傳目標未固定")
	}
	b, e := catalog.Wire(d)
	if e != nil {
		return e
	}
	payload := map[string]any{"message": "docs: 同步 App 名稱對照", "branch": s.Branch, "content": base64.StdEncoding.EncodeToString(b)}
	if s.Exists {
		payload["sha"] = s.SHA
	}
	return c.request(ctx, "PUT", filePath(cfg), payload, nil, 65536)
}
