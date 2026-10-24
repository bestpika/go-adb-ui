package tooling

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type versionRunner struct {
	calls  int
	output string
	err    error
}

func (r *versionRunner) Run(ctx context.Context, executable string, args []string, in io.Reader, limit int) ([]byte, error) {
	r.calls++
	if len(args) != 1 || args[0] != "version" || in != nil || limit != 4096 {
		return nil, fmt.Errorf("非唯讀版本命令")
	}
	if _, err := os.Stat(executable); err != nil {
		return nil, err
	}
	return []byte(r.output), r.err
}

func archiveFixture(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, body := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func testSpec(t *testing.T, kind string) (Spec, []byte, *versionRunner) {
	t.Helper()
	s, err := Lookup(kind)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{"platform-tools/adb.exe": "fake executable", "platform-tools/AdbWinApi.dll": "dll", "platform-tools/AdbWinUsbApi.dll": "dll", "platform-tools/NOTICE.txt": "授權聲明", "platform-tools/source.properties": "Pkg.Revision=37.0.1", "platform-tools/libwinpthread-1.dll": "dll"}
	output := "Android Debug Bridge version 1.0.41\nVersion 37.0.1-12345"
	b := archiveFixture(t, files)
	h := sha256.Sum256(b)
	s.SHA256 = hex.EncodeToString(h[:])
	return s, b, &versionRunner{output: output}
}

func fixtureClient(b []byte) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "dl.google.com" {
			return nil, fmt.Errorf("測試禁止外連")
		}
		return &http.Response{StatusCode: 200, ContentLength: int64(len(b)), Body: io.NopCloser(bytes.NewReader(b)), Request: r}, nil
	})}
}

func TestInstallPinnedToolsAndNeverOverwrite(t *testing.T) {
	for _, kind := range []string{"adb"} {
		t.Run(kind, func(t *testing.T) {
			s, b, runner := testSpec(t, kind)
			dir := t.TempDir()
			var phases []string
			first, err := install(context.Background(), dir, s, fixtureClient(b), runner, func(p Progress) { phases = append(phases, p.Phase) })
			if err != nil {
				t.Fatal(err)
			}
			second, err := install(context.Background(), dir, s, fixtureClient(b), runner, nil)
			if err != nil || first.Path == second.Path || runner.calls != 2 || len(phases) < 4 {
				t.Fatal(first, second, err, phases)
			}
			for _, result := range []Result{first, second} {
				if !filepath.IsAbs(result.Path) {
					t.Fatal("非絕對路徑")
				}
				notice := "NOTICE"
				if kind == "adb" {
					notice = "NOTICE.txt"
				}
				text, err := os.ReadFile(filepath.Join(filepath.Dir(result.Path), notice))
				if err != nil || string(text) != "授權聲明" {
					t.Fatal("授權未保留", err)
				}
			}
			entries, _ := os.ReadDir(filepath.Join(dir, kind))
			if len(entries) != 2 {
				t.Fatal("暫存未清除", entries)
			}
		})
	}
}

func TestDownloadFailuresNeverExecuteOrLeavePartialFiles(t *testing.T) {
	for _, mode := range []string{"hash", "http", "length", "size", "network", "zip", "missing", "version", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			s, b, runner := testSpec(t, "adb")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch mode {
			case "hash":
				s.SHA256 = strings.Repeat("0", 64)
			case "zip":
				b = []byte("invalid zip")
			case "missing":
				b = archiveFixture(t, map[string]string{"platform-tools/adb.exe": "fake"})
			case "version":
				runner.output = "Android Debug Bridge wrong-version"
			case "cancel":
				cancel()
			}
			if mode == "zip" || mode == "missing" {
				h := sha256.Sum256(b)
				s.SHA256 = hex.EncodeToString(h[:])
			}
			client := fixtureClient(b)
			base := client.Transport
			client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				if mode == "network" {
					return nil, fmt.Errorf("離線")
				}
				resp, err := base.RoundTrip(r)
				if mode == "http" {
					resp.StatusCode = 503
				}
				if mode == "length" {
					resp.ContentLength++
				}
				if mode == "size" {
					resp.ContentLength = maxDownload + 1
				}
				return resp, err
			})
			dir := t.TempDir()
			if _, err := install(ctx, dir, s, client, runner, nil); err == nil {
				t.Fatal("失敗仍安裝")
			}
			if mode != "version" && runner.calls != 0 {
				t.Fatal("驗證前執行工具")
			}
			entries, _ := os.ReadDir(filepath.Join(dir, s.Kind))
			if len(entries) != 0 {
				t.Fatal("殘留失敗下載", entries)
			}
		})
	}
}

func TestRejectUnsafeArchives(t *testing.T) {
	for _, name := range []string{"../outside", "/absolute", "C:/absolute", `folder\file`, "dir/../file", "dir//file", "CON.txt", "LPT1", "file.", "file ", "file:stream", "folder/./file"} {
		t.Run(name, func(t *testing.T) {
			b := archiveFixture(t, map[string]string{name: "unsafe"})
			archive := filepath.Join(t.TempDir(), "archive.zip")
			if err := os.WriteFile(archive, b, 0600); err != nil {
				t.Fatal(err)
			}
			s, _ := Lookup("adb")
			if err := extract(context.Background(), archive, filepath.Join(t.TempDir(), "payload"), s); err == nil {
				t.Fatal("接受不安全路徑")
			}
		})
	}
	for _, mode := range []string{"symlink", "duplicate", "huge", "prefix"} {
		t.Run(mode, func(t *testing.T) {
			var b bytes.Buffer
			w := zip.NewWriter(&b)
			h := &zip.FileHeader{Name: "platform-tools/adb.exe", Method: zip.Store}
			if mode == "symlink" {
				h.SetMode(os.ModeSymlink | 0700)
			}
			if mode == "prefix" {
				h.Name = "outside/adb.exe"
			}
			f, _ := w.CreateHeader(h)
			_, _ = io.WriteString(f, "fake")
			if mode == "duplicate" {
				f, _ = w.Create("PLATFORM-TOOLS/ADB.EXE")
				_, _ = io.WriteString(f, "fake")
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			data := b.Bytes()
			if mode == "huge" { // Central-directory uncompressed size is deliberately oversized.
				i := bytes.Index(data, []byte{'P', 'K', 1, 2})
				for j := 0; j < 4; j++ {
					data[i+24+j] = 0xff
				}
			}
			archive := filepath.Join(t.TempDir(), "archive.zip")
			if err := os.WriteFile(archive, data, 0600); err != nil {
				t.Fatal(err)
			}
			s, _ := Lookup("adb")
			if mode == "prefix" {
				s, _ = Lookup("adb")
			}
			if err := extract(context.Background(), archive, filepath.Join(t.TempDir(), "payload"), s); err == nil {
				t.Fatal("接受不安全封裝")
			}
		})
	}
}

func TestCatalogAndHTTPSRestrictions(t *testing.T) {
	if _, err := Lookup("other"); err == nil {
		t.Fatal("接受任意工具")
	}
	for _, kind := range []string{"adb"} {
		s, _ := Lookup(kind)
		u, _ := url.Parse(s.URL)
		if !officialURL(u) || len(s.SHA256) != 64 || strings.Contains(s.URL, "latest") {
			t.Fatal(s)
		}
	}
	for _, address := range []string{"http://dl.google.com/a", "https://evil.example/a", "https://dl.google.com.evil.example/a", "https://user@dl.google.com/a", "https://dl.google.com:444/a"} {
		u, _ := url.Parse(address)
		if officialURL(u) {
			t.Fatal(address)
		}
		r, _ := http.NewRequest(http.MethodGet, address, nil)
		if officialClient().CheckRedirect(r, nil) == nil {
			t.Fatal("允許非官方重新導向", address)
		}
	}
	r, _ := http.NewRequest(http.MethodGet, "https://dl.google.com/official", nil)
	if officialClient().CheckRedirect(r, nil) != nil || officialClient().CheckRedirect(r, make([]*http.Request, 3)) == nil {
		t.Fatal("重新導向上限不正確")
	}
}

type zeroReader struct{}

func (zeroReader) Read(b []byte) (int, error) { clear(b); return len(b), nil }

func TestDownloadStreamingLimitAndMidTransferCancel(t *testing.T) {
	for _, cancelTransfer := range []bool{false, true} {
		t.Run(fmt.Sprint(cancelTransfer), func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s, _, runner := testSpec(t, "adb")
			client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, ContentLength: -1, Body: io.NopCloser(io.LimitReader(zeroReader{}, maxDownload+100)), Request: r}, nil
			})}
			dir := t.TempDir()
			_, err := install(ctx, dir, s, client, runner, func(p Progress) {
				if cancelTransfer && p.Bytes > 0 {
					cancel()
				}
			})
			if err == nil || runner.calls != 0 {
				t.Fatal("超限或取消仍執行", err)
			}
			entries, _ := os.ReadDir(filepath.Join(dir, s.Kind))
			if len(entries) != 0 {
				t.Fatal("殘留未完成下載")
			}
		})
	}
}

func TestOfficialArchivesOffline(t *testing.T) {
	dir := os.Getenv("GO_ADB_UI_TOOL_ARCHIVES")
	if dir == "" {
		t.Skip("未指定本機官方封裝；不連線或執行真實 ADB")
	}
	for _, kind := range []string{"adb"} {
		s, _ := Lookup(kind)
		name := "platform-tools.zip"
		output := "Android Debug Bridge version 1.0.41\nVersion 37.0.1-fixture"
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := install(context.Background(), t.TempDir(), s, fixtureClient(b), &versionRunner{output: output}, nil); err != nil {
			t.Fatal(kind, err)
		}
	}
}
