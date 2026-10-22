package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/store"
)

type busyCode int

func (b busyCode) Error() string { return "busy fixture" }
func (b busyCode) Code() int     { return int(b) }

func TestEveryRepositoryPathRevokesOnStorageFailure(t *testing.T) {
	checks := map[string]func(*Application) error{
		"local-name-read": func(a *Application) error {
			var value any
			return (recoveryRecords{a}).Get(a.ctx, "app-name", "key", &value)
		},
		"local-name-write": func(a *Application) error {
			return (recoveryRecords{a}).Put(a.ctx, "app-name", "key", "value")
		},
		"play-clear": func(a *Application) error { return a.play.Clear(a.ctx) },
		"game-start": func(a *Application) error {
			return a.games.Start(a.ctx, "device", 0, "session", "org.example.game")
		},
		"game-history": func(a *Application) error {
			_, err := (recoveryRecords{a}).ListRecords(a.ctx, "game_session", 100)
			return err
		},
		"history": func(a *Application) error { return a.loadHistory(Command{Serial: "usb"}) },
		"events":  func(a *Application) error { return a.loadEvents(Command{Serial: "usb"}) },
		"chart-events": func(a *Application) error {
			_, err := a.historyMarkers(a.ctx, &store.Comparison{Device: "device", From: time.Now().Add(-time.Hour), To: time.Now()})
			return err
		},
	}
	for name, check := range checks {
		t.Run(name, func(t *testing.T) {
			a, err := Open(t.TempDir(), false)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			a.views["usb"] = View{Identity: device.Identity{ID: "device", Session: "session"}}
			a.stopConfirmation = &StopConfirmation{Token: "stop"}
			a.storeConfirmation = &StoreConfirmation{Token: "store"}
			a.wirelessConfirmation = &WirelessConfirmation{Token: "wireless"}
			a.storeAuthorizations["operation"] = true
			if err = a.db.Close(); err != nil {
				t.Fatal(err)
			}
			if err = check(a); err == nil {
				t.Fatal("storage failure hidden")
			}
			if !a.databaseFailed() || !a.executor.Emergency.Load() || a.stopConfirmation != nil || a.storeConfirmation != nil || a.wirelessConfirmation != nil || len(a.storeAuthorizations) != 0 {
				t.Fatal("repository error did not revoke all authorization")
			}
			// A callback under game.persist must not publish and deadlock on Snapshot.
			a.publish()
		})
	}
}

func TestDataErrorClassification(t *testing.T) {
	for _, tc := range []struct {
		name      string
		err       error
		emergency bool
	}{
		{"not-found", sql.ErrNoRows, false},
		{"cancelled", context.Canceled, false},
		{"deadline", context.DeadlineExceeded, false},
		{"resource-limit", fmt.Errorf("query: %w", store.ErrLimit), false},
		{"queue-full", store.ErrQueueFull, true},
		{"busy-extended", fmt.Errorf("query: %w", busyCode(261)), true},
		{"locked", busyCode(6), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, err := Open(t.TempDir(), false)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			a.databaseFault(tc.err)
			if a.databaseFailed() || a.executor.Emergency.Load() != tc.emergency {
				t.Fatal("transient, missing, or limited data treated as corruption")
			}
		})
	}
}

func TestMissingCacheAndRecordBudgetDoNotLatchRescue(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	r := recoveryRecords{a}
	var value any
	if err = r.Get(a.ctx, "app-name", "missing", &value); !errors.Is(err, sql.ErrNoRows) || a.databaseFailed() || a.executor.Emergency.Load() {
		t.Fatal("normal cache miss latched rescue")
	}
	if err = r.PutRecords(a.ctx, []store.Record{{Kind: "fixture", Key: "1", Value: 1}, {Kind: "fixture", Key: "2", Value: 2}}); err != nil {
		t.Fatal(err)
	}
	if _, err = r.ListRecords(a.ctx, "fixture", 1); !errors.Is(err, store.ErrLimit) || a.databaseFailed() {
		t.Fatal("read budget latched corruption", err)
	}
}
