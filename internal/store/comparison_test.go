package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

func TestComparisonWholeRangePeaksGapsScope(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	from := time.Unix(1700000000, 0)
	add := func(device string, user int, pkg, session, status string, seconds int, value *int64) {
		t.Helper()
		at := from.Add(time.Duration(seconds) * time.Second)
		if err := s.Sample(ctx, Sample{Device: device, User: user, Package: pkg, Session: session, Status: status, Started: at, Completed: at, Value: value}); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 1201; i++ {
		v := int64(10)
		if i == 1 {
			v = 999999
		}
		add("one", 0, "org.example.one", "a", "valid", i, &v)
	}
	add("one", 0, "org.example.one", "a", "timeout", 1201, nil)
	v := int64(50)
	add("one", 0, "org.example.one", "b", "valid", 1202, &v)
	add("one", 0, "org.example.one", "b", "valid", 1500, &v)
	add("two", 0, "org.example.one", "a", "valid", 0, &v)
	add("one", 10, "org.example.one", "a", "valid", 0, &v)
	add("one", 0, "org.example.two", "a", "not_running", 0, nil)
	p, err := s.Compare(ctx, "one", 0, []string{"org.example.one", "org.example.two"}, from, from.Add(1800*time.Second), 60, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Series) != 2 || p.Series[0].Samples != 1204 || p.Series[1].Missing != 1 || p.Series[0].Buckets[0].Max != 999999 {
		t.Fatalf("range/peak/scope: %+v", p)
	}
	if len(p.Series[0].Buckets) > 60 {
		t.Fatal("unbounded output")
	}
	var missing, gap bool
	for _, b := range p.Series[0].Buckets {
		if b.Missing > 0 && b.Break {
			missing = true
		}
		if b.Index == 50 && b.Break {
			gap = true
		}
	}
	if !missing || !gap {
		t.Fatal("lost gaps")
	}
	if _, err = s.Compare(ctx, "one", 0, []string{"x", "x"}, from, from.Add(time.Hour), 60, time.Second); err == nil {
		t.Fatal("duplicates")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = s.Compare(cancelled, "one", 0, []string{"x"}, from, from.Add(time.Hour), 60, time.Second); err == nil {
		t.Fatal("cancel ignored")
	}
}
