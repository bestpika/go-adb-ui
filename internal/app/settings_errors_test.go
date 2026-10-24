package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func TestSettingsFailureRevokesWithoutDatabaseRescue(t *testing.T) {
	for _, kind := range []string{"theme", "save-endpoint", "settings", "track", "protect", "forget-monitor"} {
		t.Run(kind, func(t *testing.T) {
			a, err := Open(t.TempDir(), false)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			ctx, cancel := context.WithCancel(a.ctx)
			defer cancel()
			rt := newAutoRuntime()
			rt.mode, rt.engine.Armed = "armed", true
			id := device.Identity{ID: "0123456789abcdef0123456789abcdef", Session: "connection"}
			a.workers["fake"] = worker{ctx: ctx, cancel: cancel, auto: rt}
			a.views["fake"] = View{Identity: id, Selected: true, AutomationMode: "armed"}
			a.settings.Devices = []string{scope(id)}
			a.stopConfirmation = &StopConfirmation{Token: "stop"}
			a.storeConfirmation = &StoreConfirmation{Token: "store"}
			a.wirelessConfirmation = &WirelessConfirmation{Token: "wireless"}
			a.storeAuthorizations["operation"] = true
			// An owned test directory at the destination forces atomic replacement
			// to fail, without filling the user's disk or changing permissions.
			path := filepath.Join(a.directory, "settings.json")
			if err = os.Mkdir(path, 0700); err != nil {
				t.Fatal(err)
			}
			c := Command{Kind: kind, Serial: "fake", Package: "org.example.app", Confirmed: true}
			switch kind {
			case "theme":
				c.Text = "dark"
			case "save-endpoint":
				c.Text = "192.0.2.1:5555"
			case "settings":
				b, _ := json.Marshal(a.settings.Tuning())
				c.Text = string(b)
			case "forget-monitor":
				c.Text = scope(id)
			}
			if err = a.command(c); err == nil {
				t.Fatal("write unexpectedly succeeded")
			}
			if !a.executor.Emergency.Load() || rt.engine.Armed || rt.mode != "observe" || a.settingsError == "" || !a.resumeBlocked {
				t.Fatal("authorization survived settings failure")
			}
			if a.stopConfirmation != nil || a.storeConfirmation != nil || a.wirelessConfirmation != nil || len(a.storeAuthorizations) != 0 {
				t.Fatal("confirmation survived")
			}
			if a.databaseFailed() {
				t.Fatal("settings error misclassified as SQLite corruption")
			}
			if err = a.db.Put(a.ctx, "test", "still-writable", true); err != nil {
				t.Fatal(err)
			}
			if _, err = a.db.Audit(a.ctx, store.Event{Kind: "test", Result: "diagnostic"}); err != nil {
				t.Fatal(err)
			}
			a.publish()
			if err = os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if err = a.command(Command{Kind: "theme", Text: "system"}); err != nil {
				t.Fatal(err)
			}
			if a.settingsError != "" || !a.executor.Emergency.Load() || rt.engine.Armed {
				t.Fatal("saving repaired settings must not restore authorization")
			}
		})
	}
}

func TestInvalidSettingsDoNotRevoke(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err = a.command(Command{Kind: "save-endpoint", Text: "not-an-endpoint"}); err == nil {
		t.Fatal("invalid accepted")
	}
	if a.executor.Emergency.Load() || a.settingsError != "" {
		t.Fatal("input error classified as persistence failure")
	}
}
