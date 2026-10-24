package app

import (
	"context"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/device"
	"path/filepath"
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

func TestBrowserOnlyManualStopDoesNotAuthorizeAutomation(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	f := &ruleRunner{}
	target := &device.Android{Serial: "fake", Client: adb.New("fake-only", f)}
	target.Identity, err = target.ReadIdentity(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	target.Identity.Session = "session"
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	a.mu.Lock()
	a.client = target.Client
	a.browsers = map[string]worker{}
	a.browsers[target.Serial] = worker{ctx: ctx, cancel: cancel, android: target}
	a.views[target.Serial] = View{Serial: target.Serial, Identity: target.Identity, Opened: true, Connection: "connection"}
	a.mu.Unlock()
	if _, _, err = a.stopTarget(target.Serial); err == nil {
		t.Fatal("共用自動停止目標不可接受 browser")
	}
	if err = a.prepareStop(Command{Serial: target.Serial, Package: "org.example.small"}); err != nil {
		t.Fatal(err)
	}
	proof := *a.stopConfirmation
	if len(f.sent) != 0 {
		t.Fatal("準備確認不可停止")
	}
	if err = a.confirmStop(Command{Text: proof.Token, Confirmed: true}); err != nil || len(f.sent) != 1 {
		t.Fatal(err, f.sent)
	}
	if err = a.prepareStop(Command{Serial: target.Serial, Package: "org.example.small"}); err != nil {
		t.Fatal(err)
	}
	proof = *a.stopConfirmation
	a.mu.Lock()
	v := a.views[target.Serial]
	v.Connection = "changed"
	a.views[target.Serial] = v
	a.mu.Unlock()
	if err = a.confirmStop(Command{Text: proof.Token, Confirmed: true}); err == nil || len(f.sent) != 1 {
		t.Fatal("過期連線不可停止", err)
	}
}

func TestControlListPersistsOnlyForVerifiedScope(t *testing.T) {
	dir := t.TempDir()
	a, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	id := device.Identity{ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", User: 10}
	a.mu.Lock()
	a.views["one"] = View{Identity: id, Opened: true, Connection: "connection"}
	a.mu.Unlock()
	c := Command{Kind: "control-list", Serial: "one", Text: "stale", Packages: []string{"org.example.app"}}
	if err = a.saveControlList(c); err == nil {
		t.Fatal("過期連線不可存")
	}
	c.Text = "connection"
	if err = a.saveControlList(c); err != nil {
		t.Fatal(err)
	}
	s, err := config.Load(filepath.Join(dir, "settings.json"))
	if err != nil || len(s.ControlLists[scope(id)]) != 1 || len(a.workers) != 0 {
		t.Fatal(s.ControlLists, err)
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
