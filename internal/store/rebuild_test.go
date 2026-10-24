package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRebuildClearsBrokenDatabaseAndEverySidecarWithoutBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.WriteFile(path+suffix, []byte("損毀原始資料"+suffix), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := Rebuild(path); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Stat(path + suffix); !os.IsNotExist(err) {
			t.Fatal("附檔未清除", suffix, err)
		}
	}
	files, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(files) != 1 || files[0].Name() != "history.db" {
		t.Fatal("重建不應產生備份或標記", files, err)
	}
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := Rebuild(filepath.Join(t.TempDir(), "history.db")); err != nil {
		t.Fatal("缺少原庫也應可建立空庫", err)
	}
}

func TestRebuildClearsAllDatabaseRecordsAndLeavesOtherFilesAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "history.db")
	db, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	now := time.Now()
	if err := db.Sample(ctx, Sample{Device: "fake", Session: "one", Started: now, Completed: now, Status: "timeout"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Audit(ctx, Event{Device: "fake", Kind: "stop", Result: "prepared"}); err != nil {
		t.Fatal(err)
	}
	if err := db.Put(ctx, "game", "prior", true); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "history.db.migration-1.db")
	if err := os.WriteFile(other, []byte("其他檔案不動"), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := Rebuild(path); err != nil {
			t.Fatal(err)
		}
		db, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"samples", "events", "records"} {
			var count int
			if err := db.db.QueryRow("SELECT count(*) FROM " + table).Scan(&count); err != nil || count != 0 {
				t.Fatal("資料庫紀錄未清空", table, count, err)
			}
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := os.ReadFile(other); err != nil || string(b) != "其他檔案不動" {
		t.Fatal("影響其他檔案", string(b), err)
	}
}

func TestRebuildRejectsNonRegularSidecarWithoutDeletingOriginal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	if err := os.WriteFile(path, []byte("原庫"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path+"-wal", 0700); err != nil {
		t.Fatal(err)
	}
	if err := Rebuild(path); err == nil {
		t.Fatal("接受非一般附檔")
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(b, []byte("原庫")) {
		t.Fatal(string(b), err)
	}
	if err := os.Remove(path + "-wal"); err != nil {
		t.Fatal(err)
	}
	if err := Rebuild(path); err != nil {
		t.Fatal("問題排除後應可重試", err)
	}
}
