package diagnostics

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestTailBoundedReadOnly(t *testing.T) {
	p := filepath.Join(t.TempDir(), "中文 空白.log")
	body := strings.Repeat("中文日誌\r\n", 10000)
	if err := os.WriteFile(p, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	text, truncated, err := Tail(p, 1024)
	if err != nil || !truncated || !utf8.ValidString(text) || len(text) > 1030 {
		t.Fatalf("tail %d %t %v", len(text), truncated, err)
	}
	got, _ := os.ReadFile(p)
	if string(got) != body {
		t.Fatal("modified original")
	}
	if _, _, err = Tail(filepath.Dir(p), 1024); err == nil {
		t.Fatal("directory accepted")
	}
	if _, _, err = Tail(p, 64<<10+1); err == nil {
		t.Fatal("unbounded read accepted")
	}
	if _, _, err = Tail(p+"missing", 1024); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
