package buildinfo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/config"
)

func TestNextBoundaries(t *testing.T) {
	for _, tc := range []struct{ previous, at, want string }{
		{"", "2026-10-20T15:59:59Z", "2026.293.1"},
		{"2026.293.8", "2026-10-20T16:00:00Z", "2026.294.1"},
		{"2026.294.8", "2026-10-21T23:00:00+09:00", "2026.294.9"},
		{"2026.365.9", "2026-12-31T16:00:00Z", "2027.1.1"},
		{"2024.365.3", "2024-12-30T16:00:00Z", "2024.366.1"},
		{"2024.366.3", "2024-12-31T16:00:00Z", "2025.1.1"},
	} {
		t.Run(tc.at, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.at)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Next(tc.previous, now)
			if err != nil || got != tc.want {
				t.Fatal(got, err)
			}
		})
	}
	now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	for _, prev := range []string{"2027.1.1", "2026.295.1", "2026.294." + strconv.Itoa(int(^uint(0)>>1)), "bad"} {
		if _, err := Next(prev, now); err == nil {
			t.Fatal(prev)
		}
	}
	for _, year := range []int{0, 999, 10000} {
		if _, err := Next("", time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)); err == nil {
			t.Fatal(year)
		}
	}
}

func TestCompareNumeric(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"2026.9.10", "2026.10.1", -1}, {"2026.10.10", "2026.10.9", 1},
		{"2026.10.1", "2026.10.1", 0}, {"2027.1.1", "2026.365.999", 1},
	} {
		got, err := Compare(tc.a, tc.b)
		if err != nil || got != tc.want {
			t.Fatal(tc, got, err)
		}
	}
	if _, err := Compare("2026.01.1", "2026.1.1"); err == nil {
		t.Fatal("接受補零")
	}
	if _, err := Compare("2026.1.1", "bad"); err == nil {
		t.Fatal("接受無效版號")
	}
}

func TestReadVersionBytes(t *testing.T) {
	for _, text := range []string{"", "2026.294.1", "\ufeff2026.294.1\r\n", "2026.294.1\n\n", "2026.294.1 \n", "2026.366.1\n", "2026.0294.1\n", "2026.294.1\r\r\n", string([]byte{0xff, '\n'})} {
		t.Run(fmt.Sprintf("%q", text), func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "VERSION")
			os.WriteFile(p, []byte(text), 0600)
			if _, err := Read(p); err == nil {
				t.Fatal("接受無效檔案")
			}
		})
	}
	for _, text := range []string{"2026.294.1\n", "2026.294.1\r\n"} {
		p := filepath.Join(t.TempDir(), "VERSION")
		os.WriteFile(p, []byte(text), 0600)
		v, err := Read(p)
		if err != nil || v != "2026.294.1" {
			t.Fatal(v, err)
		}
	}
	dir := t.TempDir()
	if _, err := Read(dir); err == nil {
		t.Fatal("接受資料夾")
	}
	if _, err := Check(dir, false); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if v, err := Check(dir, true); v != "" || err != nil {
		t.Fatal(v, err)
	}
}

func TestBumpFilesAndReadOnlyChecks(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	if _, err := Bump(dir, "", false, now); err == nil {
		t.Fatal("未確認仍寫入")
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 0 {
		t.Fatal(entries)
	}
	v, err := Bump(dir, "", true, now)
	if err != nil || v != "2026.294.1" {
		t.Fatal(v, err)
	}
	p := filepath.Join(dir, "VERSION")
	b, _ := os.ReadFile(p)
	if string(b) != "2026.294.1\r\n" {
		t.Fatal(string(b))
	}
	info, _ := os.Stat(p)
	audit, _ := os.ReadFile(filepath.Join(dir, "VERSION.history.json"))
	for i := 0; i < 3; i++ {
		if got, err := Check(dir, false); got != v || err != nil {
			t.Fatal(got, err)
		}
	}
	after, _ := os.Stat(p)
	afterAudit, _ := os.ReadFile(filepath.Join(dir, "VERSION.history.json"))
	if !info.ModTime().Equal(after.ModTime()) || !bytes.Equal(audit, afterAudit) {
		t.Fatal("唯讀驗證改檔")
	}
	if _, err = Bump(dir, "", true, now); err == nil {
		t.Fatal("首號重複要求未阻擋")
	}
	next, err := Bump(dir, v, true, now)
	if next != "2026.294.2" || err != nil {
		t.Fatal(next, err)
	}
	if _, err = Bump(dir, v, true, now); err == nil {
		t.Fatal("舊預期版號覆寫")
	}
	if _, err = Bump(dir, next, true, now.Add(-48*time.Hour)); err == nil {
		t.Fatal("日期倒退")
	}
}

func TestInterruptedBumpNeverRetries(t *testing.T) {
	for failAt := 1; failAt <= 3; failAt++ {
		t.Run(strconv.Itoa(failAt), func(t *testing.T) {
			dir := t.TempDir()
			now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
			calls := 0
			_, err := bump(dir, "", true, now, func(path string, b []byte) error {
				calls++
				if calls == failAt {
					return fmt.Errorf("模擬磁碟不可寫")
				}
				return config.AtomicWrite(path, b)
			})
			if err == nil {
				t.Fatal("未傳遞寫入錯誤")
			}
			if failAt == 1 {
				if _, err := Check(dir, true); err != nil {
					t.Fatal(err)
				}
				return
			}
			journal, _ := os.ReadFile(filepath.Join(dir, "VERSION.history.json"))
			source, _ := os.ReadFile(filepath.Join(dir, "VERSION"))
			if _, err := Check(dir, true); err == nil {
				t.Fatal("接受未完成升版")
			}
			if _, err := Bump(dir, "", true, now); err == nil {
				t.Fatal("自動重送升版")
			}
			after, _ := os.ReadFile(filepath.Join(dir, "VERSION.history.json"))
			afterSource, _ := os.ReadFile(filepath.Join(dir, "VERSION"))
			if !bytes.Equal(journal, after) || !bytes.Equal(source, afterSource) {
				t.Fatal("覆寫未結案原件")
			}
		})
	}
}

func TestBumpLockAndConcurrency(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	lock := filepath.Join(dir, ".version.lock")
	os.WriteFile(lock, []byte("外部工作"), 0600)
	if _, err := Bump(dir, "", true, now); err == nil {
		t.Fatal("忽略既有鎖")
	}
	b, _ := os.ReadFile(lock)
	if string(b) != "外部工作" {
		t.Fatal("刪除其他工作鎖")
	}
	os.Remove(lock)
	var wg sync.WaitGroup
	var wins atomic.Int32
	for i := 0; i < 8; i++ {
		wg.Go(func() {
			if _, err := Bump(dir, "", true, now); err == nil {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal(wins.Load())
	}
	if v, err := Check(dir, false); v != "2026.294.1" || err != nil {
		t.Fatal(v, err)
	}
}

func TestHistoryTamperingRefused(t *testing.T) {
	now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	for _, kind := range []string{"mismatch", "duplicate", "incomplete", "invalid-format", "trailing", "unknown-field"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			v, err := Bump(dir, "", true, now)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "VERSION.history.json")
			b, _ := os.ReadFile(path)
			var h versionHistory
			json.Unmarshal(b, &h)
			switch kind {
			case "mismatch":
				os.WriteFile(filepath.Join(dir, "VERSION"), []byte("2026.294.2\r\n"), 0600)
			case "duplicate":
				h.Entries = append(h.Entries, h.Entries[0])
			case "incomplete":
				h.Entries[0].Complete = false
			case "invalid-format":
				h.Format = 2
			}
			b, _ = json.Marshal(h)
			if kind == "trailing" {
				b = append(b, []byte(" {}")...)
			}
			if kind == "unknown-field" {
				b = bytes.Replace(b, []byte(`"Format":1`), []byte(`"Unknown":1,"Format":1`), 1)
			}
			os.WriteFile(path, b, 0600)
			if _, err := Check(dir, false); err == nil {
				t.Fatal("接受衝突紀錄")
			}
			if _, err := Bump(dir, v, true, now); err == nil {
				t.Fatal("覆寫衝突紀錄")
			}
			after, _ := os.ReadFile(path)
			if !bytes.Equal(b, after) {
				t.Fatal("改寫原件")
			}
		})
	}
}
