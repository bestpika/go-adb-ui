package buildinfo

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bestpika/go-adb-ui/internal/config"
)

// Compare orders numeric components, not their textual representation.
func Compare(a, b string) (int, error) {
	x, err := Parse(a)
	if err != nil {
		return 0, err
	}
	y, err := Parse(b)
	if err != nil {
		return 0, err
	}
	for i := range x {
		if x[i] < y[i] {
			return -1, nil
		}
		if x[i] > y[i] {
			return 1, nil
		}
	}
	return 0, nil
}

// Read reads the sole build version source without changing it. A missing file
// is distinct from an empty, malformed, BOM-prefixed or non-regular file.
func Read(path string) (string, error) {
	b, err := limitedFile(path, 128)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) || bytes.HasPrefix(b, []byte{0xef, 0xbb, 0xbf}) || !bytes.HasSuffix(b, []byte{'\n'}) {
		return "", fmt.Errorf("VERSION 必須為 UTF-8 無 BOM、單行版號加換行")
	}
	v := strings.TrimSuffix(strings.TrimSuffix(string(b), "\n"), "\r")
	if _, err = Parse(v); err != nil {
		return "", err
	}
	return v, nil
}

type versionEntry struct {
	Before, After string
	At            time.Time
	Complete      bool
}
type versionHistory struct {
	Format  int
	Entries []versionEntry
}

func limitedFile(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("版號檔案不是一般檔案或超出大小限制")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err == nil && int64(len(b)) > limit {
		err = fmt.Errorf("版號檔案超出大小限制")
	}
	return b, err
}

func history(directory, current string) (versionHistory, error) {
	h := versionHistory{Format: 1}
	b, err := limitedFile(filepath.Join(directory, "VERSION.history.json"), 1<<20)
	if errors.Is(err, os.ErrNotExist) {
		return h, nil
	}
	if err != nil {
		return h, err
	}
	decoder := json.NewDecoder(bytes.NewReader(b))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&h); err != nil {
		return h, err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return h, fmt.Errorf("升版紀錄含額外資料")
	}
	if h.Format != 1 || len(h.Entries) == 0 || len(h.Entries) > 10000 {
		return h, fmt.Errorf("升版紀錄格式或筆數無效")
	}
	seen := map[string]bool{}
	for i, e := range h.Entries {
		candidate, err := Next(e.Before, e.At)
		if err != nil || e.At.IsZero() || candidate != e.After || !e.Complete || seen[e.After] || (i > 0 && e.Before != h.Entries[i-1].After) {
			return h, fmt.Errorf("升版紀錄不一致或有未完成操作；保留原件，須人工核對")
		}
		seen[e.After] = true
	}
	if h.Entries[len(h.Entries)-1].After != current {
		return h, fmt.Errorf("VERSION 與升版紀錄不一致，禁止覆寫")
	}
	return h, nil
}

// Check validates the build source and any existing audit history, read-only.
func Check(directory string, allowMissing bool) (string, error) {
	v, err := Read(filepath.Join(directory, "VERSION"))
	if errors.Is(err, os.ErrNotExist) && allowMissing {
		_, err = history(directory, "")
		return "", err
	}
	if err != nil {
		return "", err
	}
	_, err = history(directory, v)
	return v, err
}

// Bump is never called by a build or application startup. Explicit confirmation
// and an exact expected predecessor are both required. Interrupted multi-file
// writes remain detectable; they are never silently retried or repaired.
func Bump(directory, expected string, confirmed bool, now time.Time) (string, error) {
	return bump(directory, expected, confirmed, now, config.AtomicWrite)
}

func bump(directory, expected string, confirmed bool, now time.Time, write func(string, []byte) error) (string, error) {
	if !confirmed {
		return "", fmt.Errorf("只有明確要求升版並確認後才能寫入 VERSION")
	}
	lock, err := os.OpenFile(filepath.Join(directory, ".version.lock"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", fmt.Errorf("無法取得升版鎖，請核對是否另有工具執行：%w", err)
	}
	defer func() { lock.Close(); os.Remove(lock.Name()) }()
	current, err := Check(directory, true)
	if err != nil {
		return "", err
	}
	if current != expected {
		return "", fmt.Errorf("預期版號與目前 VERSION 不同，不覆寫")
	}
	candidate, err := Next(current, now)
	if err != nil {
		return "", err
	}
	if current != "" {
		order, err := Compare(candidate, current)
		if err != nil || order <= 0 {
			return "", fmt.Errorf("候選版號沒有遞增")
		}
	}
	h, err := history(directory, current)
	if err != nil {
		return "", err
	}
	if len(h.Entries) >= 10000 {
		return "", fmt.Errorf("升版紀錄達上限，須人工封存核對")
	}
	h.Entries = append(h.Entries, versionEntry{Before: current, After: candidate, At: now.UTC()})
	writeHistory := func() error {
		b, err := json.MarshalIndent(h, "", "  ")
		if err != nil {
			return err
		}
		if len(b)+2 > 1<<20 {
			return fmt.Errorf("升版紀錄超出大小限制")
		}
		b = bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n"))
		return write(filepath.Join(directory, "VERSION.history.json"), append(b, '\r', '\n'))
	}
	// Reserve the candidate durably before changing the sole version source.
	if err = writeHistory(); err != nil {
		return "", err
	}
	if err = write(filepath.Join(directory, "VERSION"), []byte(candidate+"\r\n")); err != nil {
		return "", err
	}
	h.Entries[len(h.Entries)-1].Complete = true
	if err = writeHistory(); err != nil {
		return "", err
	}
	return candidate, nil
}
