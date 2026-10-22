package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestHistoryAudit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "history.db")
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { s.Close() })
	ctx := context.Background()
	now := time.Now()
	if e = s.Sample(ctx, Sample{Device: "fake", Session: "one", Started: now, Completed: now, Status: "timeout"}); e != nil {
		t.Fatal(e)
	}
	id, e := s.Audit(ctx, Event{Device: "fake", Kind: "stop", Result: "prepared"})
	if e != nil {
		t.Fatal(e)
	}
	s.Close()
	s, e = Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	v, e := s.History(ctx, "fake", 0, "", now.Add(-time.Second), now.Add(time.Second), 10)
	if e != nil || len(v) != 1 || v[0].Value != nil {
		t.Fatal(v, e)
	}
	if e = s.Cleanup(ctx, 1, 16<<20); e != nil {
		t.Fatal(e)
	}
	events, e := s.Events(ctx, "fake", 10)
	if e != nil || len(events) != 1 || events[0].Result != "prepared" {
		t.Fatal(events, e)
	}
	if e = s.Finish(ctx, id, "unknown", "取消不代表未生效"); e != nil {
		t.Fatal(e)
	}
	if e = s.Finish(ctx, id, "success", ""); e == nil {
		t.Fatal("重複結案")
	}
}
