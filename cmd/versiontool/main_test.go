package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCommandRequiresExplicitAuthorization(t *testing.T) {
	for _, args := range [][]string{{}, {"-bump"}, {"-bump", "-confirmed"}, {"-bump", "-expected", "missing"}, {"-check", "-bump"}, {"-check", "-confirmed"}, {"-check", "-expected", "missing"}, {"-check", "extra"}} {
		dir := t.TempDir()
		var out bytes.Buffer
		if err := run(append([]string{"-root", dir}, args...), &out, time.Now()); err == nil {
			t.Fatal(args)
		}
		entries, _ := os.ReadDir(dir)
		if len(entries) != 0 {
			t.Fatal("未確認仍寫入", entries)
		}
	}
}

func TestCommandCheckAndBump(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	call := func(args ...string) error {
		out.Reset()
		return run(append([]string{"-root", dir}, args...), &out, now)
	}
	if err := call("-check", "-allow-missing"); err != nil || out.Len() != 0 {
		t.Fatal(err, out.String())
	}
	if err := call("-check"); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := call("-bump", "-confirmed", "-expected", "missing"); err != nil || out.String() != "2026.294.1\n" {
		t.Fatal(err, out.String())
	}
	before, _ := os.ReadFile(filepath.Join(dir, "VERSION"))
	for i := 0; i < 2; i++ {
		if err := call("-check"); err != nil || out.String() != "2026.294.1\n" {
			t.Fatal(err, out.String())
		}
	}
	after, _ := os.ReadFile(filepath.Join(dir, "VERSION"))
	if !bytes.Equal(before, after) {
		t.Fatal("建置驗證改版號")
	}
	if err := call("-bump", "-confirmed", "-expected", "missing"); err == nil {
		t.Fatal("接受重複候選")
	}
}
