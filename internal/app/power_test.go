package app

import (
	"context"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

func TestPowerEventRevokesWithoutDeviceCommands(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	id := device.Identity{ID: "phone", Session: "connection", User: 0}
	a.mu.Lock()
	a.workers["usb"] = worker{ctx: ctx, cancel: cancel, android: &device.Android{Identity: id}, auto: newAutoRuntime()}
	a.views["usb"] = View{Serial: "usb", Identity: id, Selected: true, AutomationMode: "armed", At: time.Now()}
	a.stopConfirmation = &StopConfirmation{Token: "stop"}
	a.storeConfirmation = &StoreConfirmation{Token: "store"}
	a.storeAuthorizations["pending"] = true
	a.pending = []playstore.Operation{{ID: "pending", Original: 0, Status: "disabled"}}
	a.mu.Unlock()
	a.PowerEvent(999)
	if ctx.Err() != nil {
		t.Fatal("unknown power event cancelled work")
	}
	for _, event := range []uint32{4, 18, 7} {
		a.PowerEvent(event)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() == nil || len(a.workers) != 0 || a.stopConfirmation != nil || a.storeConfirmation != nil || len(a.storeAuthorizations) != 0 {
		t.Fatal("permissions survived power event")
	}
	if len(a.pending) != 1 || a.pending[0].Original != 0 || a.views["usb"].AutomationMode != "observe" || a.views["usb"].Selected || a.views["usb"].At.IsZero() {
		t.Fatal("recovery evidence or last value changed")
	}
}
