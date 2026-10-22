package app

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/device"
)

type reconnectRunner struct {
	base   ruleRunner
	probes atomic.Int32
}

func (f *reconnectRunner) Run(ctx context.Context, path string, args []string, in io.Reader, max int) ([]byte, error) {
	if len(args) > 0 && args[0] == "devices" {
		f.probes.Add(1)
		return []byte("List of devices attached\n192.0.2.1:5555 device model:Test\n"), nil
	}
	// Block sampling after discovery, while respecting cancellation.
	if args[len(args)-1] == "'cat' '/proc/meminfo'" {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	return f.base.Run(ctx, path, args, in, max)
}

func TestRememberSelectionPersistsAndForgetsWithoutTouchingProtection(t *testing.T) {
	dir := t.TempDir()
	a, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	key := "11111111111111111111111111111111/0"
	a.mu.Lock()
	a.settings.Protected[key] = []string{"org.example.game"}
	err = a.rememberLocked(key, true)
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	s, err := config.Load(filepath.Join(dir, "settings.json"))
	if err != nil || len(s.Devices) != 1 || s.Devices[0] != key {
		t.Fatal(s.Devices, err)
	}
	if err = a.forgetMonitor(key); err != nil {
		t.Fatal(err)
	}
	s, err = config.Load(filepath.Join(dir, "settings.json"))
	if err != nil || len(s.Devices) != 0 || len(s.Protected[key]) != 1 {
		t.Fatal(s, err)
	}
}

func TestReadOnlyReconnectRequiresVerifiedSelectionAndRespectsRevocation(t *testing.T) {
	for _, kind := range []string{"selected", "wrong-user", "wrong-device", "power", "smoke", "empty"} {
		t.Run(kind, func(t *testing.T) {
			a, err := Open(t.TempDir(), true)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			f := &reconnectRunner{}
			a.client = adb.New("fake-not-executed", f)
			id, err := (&device.Android{Client: a.client, Serial: "usb"}).ReadIdentity(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			a.smoke = false
			a.settings.Devices = []string{scope(id)}
			switch kind {
			case "wrong-user":
				a.settings.Devices = []string{fmt.Sprintf("%s/10", id.ID)}
			case "wrong-device":
				a.settings.Devices = []string{"11111111111111111111111111111111/0"}
			case "smoke":
				a.smoke = true
			case "empty":
				a.settings.Devices = nil
			}
			a.mu.Unlock()
			if kind == "power" {
				a.PowerEvent(18)
			}
			a.resumeSelected()
			a.mu.Lock()
			w, started := a.workers["192.0.2.1:5555"]
			if started && (w.expected != scope(id) || w.auto.mode != "observe" || w.auto.engine.Armed) {
				t.Error("restored side effect authorization")
			}
			if started {
				w.cancel()
			}
			a.mu.Unlock()
			if started != (kind == "selected") {
				t.Fatal("wrong selection admitted", kind, started)
			}
			if (kind == "power" || kind == "smoke" || kind == "empty") && f.probes.Load() != 0 {
				t.Fatal("revoked discovery ran")
			}
		})
	}
}
