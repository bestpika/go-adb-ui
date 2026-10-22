package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestRecentStopsScopesAndUnknownAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.db")
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	ctx := context.Background()
	for _, v := range []Event{
		{Device: "device", User: 0, Package: "org.one", Kind: "force-stop", Result: "prepared", At: now},
		{Device: "device", User: 0, Package: "org.two", Kind: "force-stop", Result: "unknown", At: now.Add(time.Minute)},
		{Device: "device", User: 0, Kind: "force-stop", Result: "aborted", At: now},
		{Device: "device", User: 10, Kind: "force-stop", Result: "success", At: now},
		{Device: "other", User: 0, Kind: "force-stop", Result: "success", At: now},
		{Device: "device", User: 0, Kind: "force-stop", Result: "success", At: now.Add(-11 * time.Minute)},
	} {
		if _, e = s.Audit(ctx, v); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	s, e = Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	v, e := s.RecentStops(ctx, "device", 0, now.Add(-10*time.Minute), 0)
	if e != nil || len(v) != 2 {
		t.Fatal(v, e)
	}
	if !v[1].At.After(now) {
		t.Fatal("future evidence discarded")
	}
	v, e = s.RecentStops(ctx, "device", 0, now.Add(-10*time.Minute), v[0].ID)
	if e != nil || len(v) != 1 || v[0].Result != "unknown" {
		t.Fatal(v, e)
	}
}
