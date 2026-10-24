package githubsync

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeHTTP func(*http.Request) (*http.Response, error)

func (f fakeHTTP) Do(r *http.Request) (*http.Response, error) { return f(r) }
func response(code int, v any) *http.Response {
	b, _ := json.Marshal(v)
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(string(b)))}
}
func TestReadAndConditionalWriteOnlyWhitelistedNameData(t *testing.T) {
	alias := "自訂名稱"
	d := catalog.Document{Format: 1, Entries: []catalog.Entry{{ID: "org.example.app", Locale: "zh-TW", Name: "原名", Alias: &alias}}}
	wire, _ := catalog.Wire(d)
	gets, puts := 0, 0
	c := Client{Token: "PRIVATE_FIXTURE", HTTP: fakeHTTP(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "api.github.com" || r.URL.Scheme != "https" || r.Header.Get("Authorization") != "Bearer PRIVATE_FIXTURE" || strings.Contains(r.URL.String(), "PRIVATE_FIXTURE") {
			t.Fatalf("unsafe request %s", r.URL)
		}
		if r.Method == "PUT" {
			puts++
			var body map[string]any
			if json.NewDecoder(r.Body).Decode(&body) != nil || body["sha"] != "fixed-sha" || body["branch"] != "main" {
				t.Fatal("unpinned upload")
			}
			b, e := base64.StdEncoding.DecodeString(body["content"].(string))
			if e != nil || strings.Contains(string(b), "PRIVATE_FIXTURE") || strings.Contains(string(b), "source") {
				t.Fatal("private fields uploaded")
			}
			parsed, e := catalog.Parse(b)
			if e != nil || parsed.Aliases["org.example.app"] != alias {
				t.Fatal("alias missing")
			}
			return response(200, map[string]any{}), nil
		}
		gets++
		switch r.URL.Path {
		case "/repos/owner/repo":
			return response(200, map[string]string{"default_branch": "main"}), nil
		case "/repos/owner/repo/branches/main":
			return response(200, map[string]string{"name": "main"}), nil
		case "/repos/owner/repo/contents/data/names.json":
			if r.URL.Query().Get("ref") != "main" {
				t.Fatal("branch changed")
			}
			return response(200, map[string]any{"type": "file", "sha": "fixed-sha", "encoding": "base64", "size": len(wire), "content": base64.StdEncoding.EncodeToString(wire)}), nil
		}
		t.Fatalf("unexpected request %s", r.URL)
		return nil, nil
	})}
	cfg := Config{"owner/repo", "data/names.json"}
	snapshot, e := c.Read(context.Background(), cfg)
	if e != nil || !snapshot.Exists || gets != 3 || puts != 0 {
		t.Fatalf("read %+v %v", snapshot, e)
	}
	if e = c.Write(context.Background(), cfg, snapshot, d); e != nil || puts != 1 {
		t.Fatal(e)
	}
}
func TestMissingFileIsDifferentFromMissingRepositoryAndFailuresAreRedacted(t *testing.T) {
	for _, code := range []int{401, 403, 404, 409, 422, 429, 500} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			calls := 0
			c := Client{Token: "PRIVATE_FIXTURE", HTTP: fakeHTTP(func(r *http.Request) (*http.Response, error) {
				calls++
				return response(code, map[string]string{"message": "PRIVATE_FIXTURE"}), nil
			})}
			if _, e := c.Read(context.Background(), Config{"owner/repo", "names.json"}); e == nil || strings.Contains(e.Error(), "PRIVATE_FIXTURE") || calls != 1 {
				t.Fatalf("failure leaked or became empty: %v", e)
			}
		})
	}
	calls := 0
	c := Client{Token: "fixture", HTTP: fakeHTTP(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return response(200, map[string]string{"default_branch": "main"}), nil
		}
		if calls == 2 {
			return response(200, map[string]string{"name": "main"}), nil
		}
		return response(404, map[string]string{}), nil
	})}
	s, e := c.Read(context.Background(), Config{"owner/repo", "names.json"})
	if e != nil || s.Exists || calls != 3 || s.Document.Format != 1 {
		t.Fatalf("missing file: %+v %v", s, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c.HTTP = fakeHTTP(func(r *http.Request) (*http.Response, error) { return nil, fmt.Errorf("PRIVATE_FIXTURE") })
	if _, e = c.Read(ctx, Config{"owner/repo", "names.json"}); !errors.Is(e, context.Canceled) {
		t.Fatal("cancellation chain lost")
	}
	for _, cfg := range []Config{{"../repo", "names.json"}, {"owner/repo", "../file"}, {"owner/repo", "/file"}, {"owner/repo", "a\\b"}, {"owner/repo", "a?b"}} {
		if cfg.Valid() {
			t.Fatalf("invalid target %+v", cfg)
		}
	}
}
