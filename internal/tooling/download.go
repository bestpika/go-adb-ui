// Package tooling downloads only explicitly selected, pinned Google tools.
package tooling

import (
	"archive/zip"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

const maxDownload = 64 << 20
const maxExtract = 128 << 20

type Spec struct {
	Kind, Name, Version, URL, SHA256, LicenseURL string
	Algorithm, Checksum                          string
	Size                                         int64
	archivePrefix, executable, versionMarker     string
}

func Lookup(kind string) (Spec, error) {
	s := Spec{Kind: kind, LicenseURL: "https://developer.android.com/studio/terms"}
	switch kind {
	case "adb":
		s.Name, s.Version = "Android SDK Platform-Tools", "37.0.1"
		s.URL = "https://dl.google.com/android/repository/platform-tools_r37.0.1-win.zip"
		s.SHA256 = "45f4d63113e895ebde0c90f194099a4676b6ac653bd28d54314a9e022bbc1a99"
		s.archivePrefix, s.executable, s.versionMarker = "platform-tools/", "adb.exe", "Version 37.0.1-"
	default:
		return Spec{}, fmt.Errorf("不支援的工具")
	}
	return s, nil
}

type Progress struct {
	Phase        string
	Bytes, Total int64
}

type Result struct {
	Path, Version string
}

type Installer struct{}

func (Installer) Install(ctx context.Context, directory string, s Spec, progress func(Progress)) (Result, error) {
	return install(ctx, directory, s, officialClient(), adb.Exec{}, progress)
}

func officialClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 || !officialURL(req.URL) {
			return fmt.Errorf("拒絕非官方或過多重新導向")
		}
		return nil
	}}
}

func officialURL(u *url.URL) bool {
	return u != nil && u.Scheme == "https" && u.Host == "dl.google.com" && u.User == nil
}

// The injectable client/runner are private test seams, never UI input.
func install(ctx context.Context, directory string, s Spec, client *http.Client, runner adb.Runner, progress func(Progress)) (Result, error) {
	report := func(p Progress) {
		if progress != nil {
			progress(p)
		}
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	root, err := filepath.Abs(filepath.Join(directory, s.Kind))
	if err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return Result{}, err
	}
	work, err := os.MkdirTemp(root, ".download-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(work) // Only the unique directory created by this call.
	archive := filepath.Join(work, "archive.zip")
	if err := download(ctx, client, s, archive, report); err != nil {
		return Result{}, err
	}
	payload := filepath.Join(work, "payload")
	report(Progress{Phase: "解壓縮與保留授權"})
	if err := extract(ctx, archive, payload, s); err != nil {
		return Result{}, err
	}
	report(Progress{Phase: "驗證工具版本"})
	version, build, err := Version(ctx, filepath.Join(payload, s.executable), s.Kind, runner)
	if err != nil {
		return Result{}, fmt.Errorf("工具版本驗證失敗：%w", err)
	}
	expected := s.Version
	if build != expected {
		return Result{}, fmt.Errorf("工具版本不符合固定版本")
	}
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	// A new destination for every attempt: never replace an existing installation.
	target := filepath.Join(root, s.Version+"-"+strings.TrimPrefix(filepath.Base(work), ".download-"))
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		return Result{}, fmt.Errorf("目的地已存在或無法確認，不覆寫")
	}
	if err := os.Rename(payload, target); err != nil {
		return Result{}, err
	}
	return Result{Path: filepath.Join(target, s.executable), Version: version}, nil
}

func download(ctx context.Context, client *http.Client, s Spec, destination string, report func(Progress)) error {
	u, err := url.Parse(s.URL)
	if err != nil || !officialURL(u) {
		return fmt.Errorf("下載來源不是 Google 官方 HTTPS")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "GoAdbUI-tool-download")
	report(Progress{Phase: "連線至 Google 官方來源"})
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("官方下載失敗：HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > maxDownload {
		return fmt.Errorf("下載超過 64 MiB 上限")
	}
	f, err := os.OpenFile(destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	var h hash.Hash = sha256.New()
	expected, algorithm := s.SHA256, "SHA-256"
	if s.Algorithm != "" {
		expected, algorithm = s.Checksum, s.Algorithm
	}
	if algorithm == "SHA-1" {
		h = sha1.New()
	} else if algorithm != "SHA-256" {
		return fmt.Errorf("不支援的校驗演算法")
	}
	if !validHash(expected, h.Size()*2) {
		return fmt.Errorf("缺少有效的官方校驗資料")
	}
	p := &progressWriter{report: report, total: max(0, resp.ContentLength)}
	n, copyErr := io.Copy(io.MultiWriter(f, h, p), io.LimitReader(&contextReader{ctx: ctx, reader: resp.Body}, maxDownload+1))
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n > maxDownload || (resp.ContentLength >= 0 && n != resp.ContentLength) || (s.Size > 0 && n != s.Size) {
		return fmt.Errorf("下載大小超限或內容不完整")
	}
	report(Progress{Phase: "核對 " + algorithm, Bytes: n, Total: n})
	if hex.EncodeToString(h.Sum(nil)) != strings.ToLower(expected) {
		return fmt.Errorf("%s 不符，未解壓縮或執行工具", algorithm)
	}
	return ctx.Err()
}

type progressWriter struct {
	report       func(Progress)
	bytes, total int64
	last         time.Time
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.bytes += int64(len(b))
	if time.Since(p.last) >= 100*time.Millisecond || p.bytes == p.total {
		p.report(Progress{Phase: "下載中", Bytes: p.bytes, Total: p.total})
		p.last = time.Now()
	}
	return len(b), nil
}

func extract(ctx context.Context, archive, directory string, s Spec) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	if len(z.File) > 512 {
		return fmt.Errorf("封裝檔案數過多")
	}
	seen := map[string]bool{}
	var total int64
	for _, entry := range z.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := strings.TrimSuffix(entry.Name, "/")
		if !safeArchiveName(name) || entry.Mode()&os.ModeSymlink != 0 || (!entry.FileInfo().IsDir() && !entry.Mode().IsRegular()) {
			return fmt.Errorf("封裝含不安全路徑或特殊檔案")
		}
		key := strings.ToLower(name)
		if seen[key] {
			return fmt.Errorf("封裝含重複路徑")
		}
		seen[key] = true
		if s.archivePrefix != "" {
			if entry.Name == s.archivePrefix {
				continue
			}
			if !strings.HasPrefix(entry.Name, s.archivePrefix) {
				return fmt.Errorf("封裝不符合預期目錄")
			}
			name = strings.TrimPrefix(name, s.archivePrefix)
		}
		target := filepath.Join(directory, filepath.FromSlash(name))
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0700); err != nil {
				return err
			}
			continue
		}
		if entry.UncompressedSize64 > maxExtract || total > maxExtract-int64(entry.UncompressedSize64) {
			return fmt.Errorf("解壓縮超過 128 MiB 上限")
		}
		total += int64(entry.UncompressedSize64)
		if err := extractFile(ctx, entry, target); err != nil {
			return err
		}
	}
	required := []string{s.executable, "NOTICE"}
	if s.Kind == "adb" {
		required = []string{"adb.exe", "AdbWinApi.dll", "AdbWinUsbApi.dll", "NOTICE.txt", "source.properties"}
	}
	for _, name := range required {
		info, err := os.Lstat(filepath.Join(directory, name))
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("官方封裝缺少必要檔案：%s", name)
		}
	}
	return nil
}

func safeArchiveName(name string) bool {
	if name == "" || strings.ContainsAny(name, "\\:\x00\r\n<>\"|?*") || path.IsAbs(name) || path.Clean(name) != name {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "." || part == ".." || strings.TrimRight(part, ". ") != part {
			return false
		}
		base := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9') {
			return false
		}
	}
	return true
}

func extractFile(ctx context.Context, entry *zip.File, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
		return err
	}
	in, err := entry.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	n, copyErr := io.Copy(out, &contextReader{ctx: ctx, reader: io.LimitReader(in, int64(entry.UncompressedSize64)+1)})
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	if uint64(n) != entry.UncompressedSize64 {
		return fmt.Errorf("解壓縮檔案大小不符")
	}
	return closeErr
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r *contextReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(b)
}
