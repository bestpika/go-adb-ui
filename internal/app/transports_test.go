package app

import (
	"context"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/automation"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func TestTransportAdmissionEvidenceAndConflict(t *testing.T) {
	for _, kind := range []string{"same", "model-only", "different-boot", "different-user"} {
		t.Run(kind, func(t *testing.T) {
			client := adb.New("not-executed", nil)
			a := &Application{client: client, views: map[string]View{}, workers: map[string]worker{}, executor: &automation.Executor{}, storeAuthorizations: map[string]bool{"old": true}}
			id := device.Identity{ID: "one", Boot: "boot-one", Session: "session-one", User: 0}
			makeWorker := func(serial string) *device.Android {
				ctx, cancel := context.WithCancel(context.Background())
				t.Cleanup(cancel)
				d := &device.Android{Serial: serial, Client: client}
				a.workers[serial] = worker{ctx: ctx, cancel: cancel, android: d}
				a.views[serial] = View{Serial: serial, Model: "same-model", Selected: true}
				return d
			}
			first := makeWorker("usb")
			if err := a.admitIdentity(first, id); err != nil {
				t.Fatal(err)
			}
			second := makeWorker("192.0.2.1:5555")
			next := id
			next.Session = "new-session"
			switch kind {
			case "model-only":
				next.ID = "another-device"
			case "different-boot":
				next.Boot = "another-boot"
			case "different-user":
				next.User = 10
			}
			err := a.admitIdentity(second, next)
			if kind == "model-only" {
				if err != nil || a.views[second.Serial].AliasOf != "" {
					t.Fatal("merged by model", err)
				}
				return
			}
			if err == nil {
				t.Fatal("duplicate/conflict allowed")
			}
			if kind == "same" {
				if a.views[second.Serial].AliasOf != "usb" || a.views[second.Serial].Selected || a.executor.Emergency.Load() {
					t.Fatal("alias not safe")
				}
				return
			}
			if len(a.workers) != 0 || !a.executor.Emergency.Load() || len(a.storeAuthorizations) != 0 {
				t.Fatal("conflict did not revoke")
			}
		})
	}
}
