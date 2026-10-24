package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/automation"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func TestObservationSummaryDoesNotBecomeStopAttempt(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	d := &device.Android{Identity: device.Identity{ID: "device", User: 10, Session: "new-session"}}
	rt := newAutoRuntime()
	for range 50 {
		rt.observations.Add(time.Now(), "org.example.game", "app-pss", "前景受保護")
	}
	a.flushObservations(context.Background(), d, rt, false)
	events, err := a.db.Events(context.Background(), "", 100)
	if err != nil || len(events) != 0 {
		t.Fatalf("premature events: %v %v", events, err)
	}
	a.flushObservations(context.Background(), d, rt, true)
	a.flushObservations(context.Background(), d, rt, true)
	events, err = a.db.Events(context.Background(), "", 100)
	if err != nil || len(events) != 1 {
		t.Fatalf("events: %v %v", events, err)
	}
	e := events[0]
	if e.Device != "device" || e.User != 10 || e.Session != "new-session" || e.Kind != "rule-observation" || e.Result != "summary" {
		t.Fatalf("scope: %+v", e)
	}
	var s automation.ObservationSummary
	if err := json.Unmarshal([]byte(e.Detail[strings.Index(e.Detail, "\n")+1:]), &s); err != nil || len(s.Entries) != 1 || s.Entries[0].Count != 50 {
		t.Fatalf("detail: %+v %v", s, err)
	}
	attempts, err := a.db.RecentStops(context.Background(), "device", 10, time.Now().Add(-time.Hour), 0)
	if err != nil || len(attempts) != 0 {
		t.Fatalf("summary became attempt: %v %v", attempts, err)
	}
}
