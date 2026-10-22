package appname

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/store"
)

type updatedNameRunner struct {
	nameRunner
	version string
}

func (r *updatedNameRunner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	b, err := r.nameRunner.Run(ctx, path, args, in, limit)
	if path == "adb" && strings.Contains(strings.Join(args, " "), "dumpsys' 'package") {
		b = append(b, []byte("\n versionCode="+r.version+"\n")...)
	}
	return b, err
}

func TestLocalNameCacheBackoffAndInstallInvalidation(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "cache.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r := &updatedNameRunner{version: "42"}
	a := &device.Android{Client: adb.New("adb", r), Serial: "fake"}
	a.Identity, err = a.ReadIdentity(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	a.Identity.Session = "cache-session"
	now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	f := Fetcher{Tool: AAPT2{Path: "aapt2", Runner: r}, Cache: db, Directory: t.TempDir(), now: func() time.Time { return now }}
	n, err := f.Lookup(context.Background(), a, "org.test")
	if err != nil || n.Local != "遊戲名稱" || r.transfers != 2 || n.Until.Sub(n.At) != 24*time.Hour {
		t.Fatal(n, err, r.transfers)
	}
	now = now.Add(time.Minute)
	if _, err = f.Lookup(context.Background(), a, "org.test"); err != nil || r.transfers != 2 {
		t.Fatal(err, r.transfers)
	}
	r.version = "43" // Same package, different installed version: the old label is not reused.
	r.limit = true
	n, err = f.Lookup(context.Background(), a, "org.test")
	if err == nil || n.Local != "" || n.Failures != 1 || n.Until.Sub(n.At) != time.Minute || r.transfers != 3 {
		t.Fatal(n, err, r.transfers)
	}
	if _, err = f.Lookup(context.Background(), a, "org.test"); err == nil || r.transfers != 3 {
		t.Fatal("negative cache did not survive a new fetcher call", err, r.transfers)
	}
	now = n.Until
	n, err = f.Lookup(context.Background(), a, "org.test")
	if err == nil || n.Failures != 2 || n.Until.Sub(n.At) != 2*time.Minute || r.transfers != 4 {
		t.Fatal(n, err, r.transfers)
	}
	now = n.Until
	r.limit = false
	n, err = f.Lookup(context.Background(), a, "org.test")
	if err != nil || n.Failures != 0 || n.Local != "遊戲名稱" || r.transfers != 6 {
		t.Fatal(n, err, r.transfers)
	}
	now = n.At.Add(-time.Second)
	if _, err = f.Lookup(context.Background(), a, "org.test"); err == nil || r.transfers != 6 {
		t.Fatal("future cache must not send", err, r.transfers)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err = f.Lookup(context.Background(), a, "org.test"); err == nil || r.transfers != 6 {
		t.Fatal("cache read failure must not start a transfer", err, r.transfers)
	}
}
