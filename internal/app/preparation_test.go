package app

import (
	"context"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func TestPreparationPreviewAndIndividualConfirmation(t *testing.T) {
	for _, tc := range []string{"confirmed", "foreground", "protected", "stale", "expired", "removed", "cooldown", "unknown"} {
		t.Run(tc, func(t *testing.T) {
			a, err := Open(t.TempDir(), true)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			f := &ruleRunner{}
			d := &device.Android{Serial: "fake", Client: adb.New("fake-only", f)}
			d.Identity, err = d.ReadIdentity(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			d.Identity.Session = "session"
			ctx, cancel := context.WithCancel(a.ctx)
			defer cancel()
			a.workers[d.Serial] = worker{ctx: ctx, cancel: cancel, android: d, auto: newAutoRuntime()}
			pss := int64(1 << 20)
			pkg := "org.example.small"
			a.views[d.Serial] = View{Serial: d.Serial, Identity: d.Identity, Apps: []device.AppReading{{Package: pkg, Status: "valid", Started: time.Now(), PSS: &pss}}}
			a.settings.Rules[scope(d.Identity)] = config.Rules{Allowed: []string{pkg}}
			if tc == "foreground" {
				f.foreground = pkg
			}
			if tc == "protected" {
				a.settings.Protected[scope(d.Identity)] = []string{pkg}
			}
			if tc == "stale" {
				v := a.views[d.Serial]
				v.Apps[0].Started = time.Now().Add(-time.Minute)
				a.views[d.Serial] = v
			}
			if err = a.previewPreparation(Command{Serial: d.Serial}); err != nil {
				t.Fatal(err)
			}
			if len(f.sent) != 0 {
				t.Fatal("preview stopped application")
			}
			if tc == "expired" {
				v := a.views[d.Serial]
				v.Preparation[0].Expires = time.Now().Add(-time.Second)
				a.views[d.Serial] = v
			}
			if tc == "removed" {
				a.settings.Rules[scope(d.Identity)] = config.Rules{}
			}
			err = a.prepareStop(Command{Kind: "prepare-prep-stop", Serial: d.Serial, Package: pkg})
			if tc == "foreground" || tc == "protected" || tc == "stale" || tc == "expired" || tc == "removed" {
				if err == nil || len(f.sent) != 0 {
					t.Fatal("unsafe candidate accepted", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if tc == "cooldown" {
				_, err = a.db.Audit(ctx, store.Event{Device: d.Identity.ID, User: 0, Package: "org.example.large", At: time.Now(), Kind: "force-stop", Result: "unknown"})
				if err != nil {
					t.Fatal(err)
				}
			}
			f.timeout = tc == "unknown"
			token := a.stopConfirmation.Token
			err = a.confirmStop(Command{Text: token, Confirmed: true})
			want := 1
			if tc == "cooldown" {
				want = 0
			}
			if len(f.sent) != want {
				t.Fatalf("sent=%d err=%v", len(f.sent), err)
			}
			if (tc == "confirmed") != (err == nil) {
				t.Fatal("unexpected result", err)
			}
			if a.confirmStop(Command{Text: token, Confirmed: true}) == nil || len(f.sent) != want {
				t.Fatal("confirmation reused")
			}
		})
	}
}
