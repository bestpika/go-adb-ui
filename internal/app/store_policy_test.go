package app

import (
	"context"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/adb"
	"testing"
)

func enableStoreManually(t *testing.T, a *Application, serial string) {
	t.Helper()
	a.mu.Lock()
	op := a.pending[0]
	a.mu.Unlock()
	if err := a.prepareStore(Command{Kind: "prepare-store-restore", Serial: serial, Text: op.ID}); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	p := *a.storeConfirmation
	a.mu.Unlock()
	if err := a.confirmStore(Command{Text: p.Token, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	waitView(t, a, serial, func(v View) bool { return v.Store != nil && v.Store.Enabled == op.Original })
}

func linkedStoreFixture(t *testing.T, original int) (*Application, *lifecycleRunner) {
	t.Helper()
	f := newLifecycleRunner()
	f.phones["one"].enabled = original
	a, e := Open(t.TempDir(), true)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.client = adb.New("fake-only", f)
	a.views["one"] = View{Serial: "one", State: "device"}
	a.mu.Unlock()
	if e = a.openDevice("one"); e != nil {
		t.Fatal(e)
	}
	waitView(t, a, "one", func(v View) bool { return v.BrowseStatus == "ready" })
	if e = a.toggle("one"); e != nil {
		t.Fatal(e)
	}
	waitView(t, a, "one", func(v View) bool { return !v.RankingAt.IsZero() })
	if e = a.gameCommand(Command{Kind: "game-start", Serial: "one", Package: "org.example.game"}); e != nil {
		t.Fatal(e)
	}
	if e = a.prepareStore(Command{Kind: "prepare-store-disable", Serial: "one"}); e != nil {
		t.Fatal(e)
	}
	a.mu.Lock()
	p := *a.storeConfirmation
	a.mu.Unlock()
	if p.Independent || p.Game == "" {
		t.Fatal(p)
	}
	if e = a.confirmStore(Command{Text: p.Token, Confirmed: true}); e != nil {
		t.Fatal(e)
	}
	waitView(t, a, "one", func(v View) bool { return v.Store != nil && v.Store.Enabled == 3 })
	return a, f
}

func TestGameLinkedStoreAutomaticallyRestoresButManualDoesNot(t *testing.T) {
	for _, original := range []int{0, 1} {
		for _, action := range []string{"game-end", "reward-failed", "tab-close", "app-close"} {
			t.Run(fmt.Sprintf("%d/%s", original, action), func(t *testing.T) {
				a, f := linkedStoreFixture(t, original)
				switch action {
				case "game-end":
					if e := a.gameCommand(Command{Kind: "game-end", Serial: "one"}); e != nil {
						t.Fatal(e)
					}
				case "reward-failed":
					if e := a.gameCommand(Command{Kind: "game-mark", Serial: "one", Text: "reward-failed"}); e != nil {
						t.Fatal(e)
					}
				case "tab-close":
					if e := a.prepareTabClose("one"); e != nil {
						t.Fatal(e)
					}
					a.mu.Lock()
					p := *a.tabConfirmation
					a.mu.Unlock()
					if e := a.confirmTabClose(Command{Text: p.Token, Confirmed: true}); e != nil {
						t.Fatal(e)
					}
					waitView(t, a, "one", func(v View) bool { return v.BrowseStatus == "closed" || v.BrowseStatus == "close-failed" })
				case "app-close":
					a.RequestClose()
					awaitLifecycle(t, a, "遊戲連動關閉復原", func(s Snapshot) bool { return s.Closing != nil && s.Closing.Phase == "ready" })
				}
				f.mu.Lock()
				writes := fmt.Sprint(f.phones["one"].writes)
				f.mu.Unlock()
				if writes != fmt.Sprint([]int{3, original}) {
					t.Fatal(writes)
				}
			})
		}
	}
}

func TestUnknownManualStoreStillBlocksSilentClose(t *testing.T) {
	a, f, _ := independentStoreFixture(t)
	a.mu.Lock()
	op := a.pending[0]
	a.mu.Unlock()
	op.Status = "unknown"
	if e := a.db.Put(context.Background(), "store-operation", op.ID, op); e != nil {
		t.Fatal(e)
	}
	a.RequestClose()
	awaitLifecycle(t, a, "未知停用仍需處理", func(s Snapshot) bool { return s.Closing != nil && s.Closing.Phase == "blocked" })
	f.mu.Lock()
	defer f.mu.Unlock()
	if fmt.Sprint(f.phones["one"].writes) != "[3]" {
		t.Fatal("未知手動來源不得自動啟用")
	}
}
