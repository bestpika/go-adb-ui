package app

import (
	"context"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
)

func TestRootRequiresConsentAndRateLimit(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err = a.rootMemory(Command{Kind: "root-memory", Package: "org.example.game"}); err == nil {
		t.Fatal("missing consent accepted")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	a.mu.Lock()
	a.workers["usb"] = worker{ctx: ctx, cancel: cancel, android: &device.Android{}}
	a.views["usb"] = View{Identity: device.Identity{ID: "test", Session: "connection"}, RootAttempt: time.Now()}
	a.mu.Unlock()
	if err = a.rootMemory(Command{Serial: "usb", Package: "org.example.game", Confirmed: true}); err == nil {
		t.Fatal("rate limit bypassed")
	}
}
