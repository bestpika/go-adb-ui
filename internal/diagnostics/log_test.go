package diagnostics

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestLogRuntimeRotationBoundedAndConcurrent(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "application.log")
	other := filepath.Join(d, "user-notes.txt")
	os.WriteFile(other, []byte("保留"), 0600)
	for round := 0; round < 2; round++ {
		l, err := OpenLog(p, 1024, 3)
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := 0; j < 20; j++ {
					if _, err := l.Write([]byte(strings.Repeat("x", 200) + "\r\n")); err != nil {
						t.Error(err)
					}
				}
			}()
		}
		wg.Wait()
		if _, err = l.Write([]byte(strings.Repeat("x", 1025))); err == nil {
			t.Fatal("oversized entry")
		}
		if err = l.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err = l.Write([]byte("closed")); err == nil {
			t.Fatal("write after close")
		}
	}
	entries, err := os.ReadDir(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 5 {
		t.Fatal(entries)
	}
	for _, entry := range entries {
		info, _ := entry.Info()
		if entry.Name() != "user-notes.txt" && info.Size() > 1024 {
			t.Fatal("unbounded", entry.Name(), info.Size())
		}
	}
	b, _ := os.ReadFile(other)
	if string(b) != "保留" {
		t.Fatal("unrelated file changed")
	}
}
func TestLogUnsafeBackupRejected(t *testing.T) {
	p := filepath.Join(t.TempDir(), "application.log")
	l, err := OpenLog(p, 1024, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	os.Mkdir(p+".1", 0700)
	if _, err = l.Write([]byte(strings.Repeat("x", 1024))); err != nil {
		t.Fatal(err)
	}
	if _, err = l.Write([]byte("next")); err == nil {
		t.Fatal("directory replaced")
	}
	if info, err := os.Stat(p + ".1"); err != nil || !info.IsDir() {
		t.Fatal("backup directory removed")
	}
}
