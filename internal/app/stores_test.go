package app

import (
	"context"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/game"
)

func TestStoreConsentConsumedAndNeverRestoredOnOpen(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if len(a.storeAuthorizations) != 0 {
		t.Fatal("重開恢復副作用授權")
	}
	for _, mode := range []string{"expired", "wrong-token", "no-consent"} {
		p := &StoreConfirmation{Token: "token", Expires: time.Now().Add(time.Minute)}
		c := Command{Text: "token", Confirmed: true}
		switch mode {
		case "expired":
			p.Expires = time.Now().Add(-time.Second)
		case "wrong-token":
			c.Text = "other"
		case "no-consent":
			c.Confirmed = false
		}
		a.storeConfirmation = p
		if err = a.confirmStore(c); err == nil || a.storeConfirmation != nil {
			t.Fatal(mode, err)
		}
	}
}

func TestStoreGuardRewardBlockAndConnection(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	id := device.Identity{ID: "fake", Session: "connection", User: 0}
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	target := &device.Android{Serial: "fake", Identity: id}
	a.mu.Lock()
	a.views["fake"] = View{Identity: id}
	a.workers["fake"] = worker{ctx: ctx, cancel: cancel, android: target}
	a.mu.Unlock()
	if err = a.games.Start(context.Background(), id.ID, id.User, id.Session, "org.game"); err != nil {
		t.Fatal(err)
	}
	var state game.State
	for _, s := range a.games.Snapshot() {
		state = s
	}
	if err = a.storeDisableGuard(target, state.Current.ID); err != nil {
		t.Fatal(err)
	}
	a.executor.Emergency.Store(true)
	if err = a.storeDisableGuard(target, state.Current.ID); err == nil {
		t.Fatal("急停未擋")
	}
	a.executor.Emergency.Store(false)
	if err = a.games.Mark(context.Background(), id.ID, id.User, id.Session, "reward-failed", "fixture"); err != nil {
		t.Fatal(err)
	}
	if err = a.storeDisableGuard(target, state.Current.ID); err == nil {
		t.Fatal("領獎異常未擋")
	}
}
