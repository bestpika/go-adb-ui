package app

import (
	"context"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
)

func TestStopConfirmationConsumedWithoutADB(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	for _, tc := range []struct {
		name      string
		expires   time.Time
		token     string
		confirmed bool
	}{
		{"expired", time.Now().Add(-time.Second), "token", true}, {"wrong_token", time.Now().Add(time.Second), "wrong", true}, {"not_confirmed", time.Now().Add(time.Second), "token", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a.stopConfirmation = &StopConfirmation{Token: "token", Serial: "does-not-exist", Expires: tc.expires}
			if e := a.confirmStop(Command{Text: tc.token, Confirmed: tc.confirmed}); e == nil {
				t.Fatal("accepted invalid confirmation")
			}
			if a.stopConfirmation != nil {
				t.Fatal("confirmation not consumed")
			}
		})
	}
}

func TestStopGuardProtectsLiveSettingsAndSession(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	id := device.Identity{ID: "id", Session: "session", Serial: "fake", User: 0}
	target := &device.Android{Identity: id, Serial: "fake"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.mu.Lock()
	a.workers["fake"] = worker{ctx: ctx, cancel: cancel, android: target}
	a.views["fake"] = View{Identity: id}
	a.mu.Unlock()
	if e := a.stopGuard(target, "org.test"); e != nil {
		t.Fatal(e)
	}
	a.mu.Lock()
	a.settings.Protected[scope(id)] = []string{"org.test"}
	a.mu.Unlock()
	if e := a.stopGuard(target, "org.test"); e == nil {
		t.Fatal("protected game allowed")
	}
	cancel()
	if e := a.stopGuard(target, "org.other"); e == nil {
		t.Fatal("cancelled session allowed")
	}
}
