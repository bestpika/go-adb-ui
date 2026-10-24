package automation

import (
	"fmt"
	"testing"
	"time"
)

func TestObservationsWindowAndBounds(t *testing.T) {
	now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	var o Observations
	for i := range 100 {
		o.Add(now.Add(time.Duration(i)*time.Millisecond), "org.example.game", "app-pss", "前景受保護")
	}
	if o.Take(now.Add(59*time.Second), false) != nil {
		t.Fatal("premature flush")
	}
	s := o.Take(now.Add(time.Minute), false)
	if s == nil || len(s.Entries) != 1 || s.Entries[0].Count != 100 || s.Entries[0].Reason != "前景受保護" {
		t.Fatalf("summary: %+v", s)
	}
	if o.Take(now, true) != nil {
		t.Fatal("duplicate flush")
	}
	for i := range 140 {
		o.Add(now, fmt.Sprint(i), "low-ram", "樣本過期")
	}
	s = o.Take(now, true)
	if len(s.Entries) != 128 || s.Overflow != 12 {
		t.Fatalf("unbounded summary: %+v", s)
	}
	o.Add(now, "pkg", "app-pss", "時間異常")
	if o.Take(now.Add(-time.Second), false) == nil {
		t.Fatal("clock rollback stalled aggregation")
	}
}
