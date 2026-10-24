package game

import (
	"context"
	"testing"
	"time"
)

func TestObservationEvidenceAndOrdering(t *testing.T) {
	s, db := openTest(t)
	ctx := context.Background()
	if e := s.Start(ctx, "phone", 0, "conn", "org.example.game"); e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	observe := func(o Observation) {
		t.Helper()
		if e := s.Observe(ctx, "phone", 0, "conn", o); e != nil {
			t.Fatal(e)
		}
	}
	observe(Observation{At: now, ForegroundChecked: true, ForegroundKnown: true, Foreground: []string{"org.example.game"}})
	observe(Observation{At: now.Add(time.Second), ForegroundChecked: true, ForegroundKnown: true, Foreground: []string{"org.example.game"}})
	if n := len(s.Snapshot()[0].Current.Markers); n != 1 {
		t.Fatal(n)
	}
	observe(Observation{At: now.Add(2 * time.Second), ForegroundChecked: true, ForegroundKnown: true, Foreground: []string{"com.android.vending"}})
	if s.Snapshot()[0].Current.Markers[1].Kind != "store-transition" {
		t.Fatal("store transition lost")
	}
	observe(Observation{At: now.Add(time.Second), ForegroundChecked: true, ForegroundKnown: true, Foreground: []string{"old.foreground"}})
	if n := len(s.Snapshot()[0].Current.Markers); n != 2 {
		t.Fatal("out of order observation accepted")
	}
	observe(Observation{At: now, ProcessesChecked: true, ProcessesKnown: true, Processes: []string{"10123/123/9"}})
	observe(Observation{At: now.Add(time.Second), ProcessesChecked: true, ProcessesKnown: true, Processes: []string{"10123/123/10"}})
	observe(Observation{At: now.Add(2 * time.Second), ProcessesChecked: true})
	c := s.Snapshot()[0].Current
	if c.ProcessesKnown || len(c.Markers) != 5 {
		t.Fatal(c)
	}
	c.Foreground[0] = "mutated"
	if s.Snapshot()[0].Current.Foreground[0] == "mutated" {
		t.Fatal("snapshot mutated evidence")
	}
	if e := s.Observe(ctx, "phone", 0, "old", Observation{At: now.Add(time.Hour), ProcessesChecked: true}); e != nil {
		t.Fatal(e)
	}
	if len(s.Snapshot()[0].Current.Markers) != 5 {
		t.Fatal("old connection changed game")
	}
	raw, e := db.ListRecords(ctx, "game_session", 10)
	if e != nil || len(raw) != 1 {
		t.Fatal(raw, e)
	}
	if e = s.End(ctx, "phone", 0, "conn", false); e != nil {
		t.Fatal(e)
	}
	observe(Observation{At: now.Add(time.Hour), ForegroundChecked: true})
	if len(s.Snapshot()[0].Current.Markers) != 5 {
		t.Fatal("ended session observed")
	}
}
