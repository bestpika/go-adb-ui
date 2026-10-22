package app

import (
	"context"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
)

func TestLocalNameChecksAreSessionScopedAndThrottled(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	a.mu.Lock()
	a.settings.AAPT2 = "never-run"
	a.workers["usb"] = worker{ctx: ctx, cancel: cancel, android: &device.Android{}}
	a.views["usb"] = View{Identity: device.Identity{Session: "session"}}
	a.nameChecks = map[string]time.Time{"session/org.test": time.Now()}
	a.mu.Unlock()
	// A nil client would panic if the throttled path launched any background work.
	if err = a.startName(Command{Kind: "name-visible", Serial: "usb", Package: "org.test"}); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	busy := a.nameBusy
	a.nameBusy = true
	a.mu.Unlock()
	if busy {
		t.Fatal("throttled request launched work")
	}
	if err = a.command(Command{Kind: "name-visible", Serial: "usb", Package: "org.other"}); err != nil {
		t.Fatal("busy automatic hint should be silent", err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.nameChecks) != 1 {
		t.Fatal("busy hint should not prevent a later retry")
	}
}
