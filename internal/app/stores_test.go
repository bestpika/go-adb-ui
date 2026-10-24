package app

import (
	"context"
	"fmt"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/game"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

func TestIndependentStoreExternalEnableThenDisableUsesNewConsent(t *testing.T) {
	for _, mode := range []string{"disable", "check", "cancel", "state-change", "connection-change"} {
		t.Run(mode, func(t *testing.T) {
			a, f, serial := independentStoreFixture(t)
			a.mu.Lock()
			old := a.pending[0]
			a.mu.Unlock()
			f.mu.Lock()
			f.phones[serial].enabled = 1
			f.mu.Unlock()
			c := Command{Kind: "prepare-store-independent", Serial: serial}
			if mode == "check" {
				c.Kind, c.Text = "prepare-store-restore", old.ID
			}
			if err := a.prepareStore(c); err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			p := *a.storeConfirmation
			if mode == "connection-change" {
				v := a.views[serial]
				v.Connection = "other-connection"
				a.views[serial] = v
			}
			a.mu.Unlock()
			if mode == "check" {
				if !p.CheckEnabled || p.ObservedEnabled != 1 {
					t.Fatal(p)
				}
			} else if p.PreviousOperation != old.ID || p.Original != 1 {
				t.Fatal(p)
			}
			if mode == "state-change" {
				f.mu.Lock()
				f.phones[serial].enabled = 0
				f.mu.Unlock()
			}
			err := a.confirmStore(Command{Text: p.Token, Confirmed: mode != "cancel"})
			if mode == "disable" || mode == "check" {
				if err != nil {
					t.Fatal(err)
				}
				rows, e := a.recovery.Reconcile(context.Background())
				if e != nil {
					t.Fatal(e)
				}
				closed := false
				for _, row := range rows {
					if row.ID == old.ID {
						closed = playstore.Closed(row) && row.Original == old.Original
					}
				}
				if !closed {
					t.Fatal("舊操作未可靠結案", rows)
				}
				if mode == "disable" {
					a.mu.Lock()
					pending := append([]playstore.Operation(nil), a.pending...)
					a.mu.Unlock()
					if len(pending) != 1 || pending[0].ID == old.ID || pending[0].Original != 1 {
						t.Fatal(pending)
					}
				}
			} else if err == nil {
				t.Fatal("取消或目標改變不得執行", mode)
			}
			f.mu.Lock()
			writes := fmt.Sprint(f.phones[serial].writes)
			f.mu.Unlock()
			want := "[3]"
			if mode == "disable" {
				want = "[3 3]"
			}
			if writes != want {
				t.Fatal("不得插入啟用指令或重用過期同意", mode, writes)
			}
		})
	}
}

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

func independentStoreFixture(t *testing.T) (*Application, *lifecycleRunner, string) {
	t.Helper()
	f := newLifecycleRunner()
	serial := "one"
	a := independentStoreWithRunner(t, serial, f)
	return a, f, serial
}

type help255Runner struct{ base adb.Runner }
type help255Exit struct{}

func (help255Exit) Error() string { return "fixture help exit 255" }
func (help255Exit) ExitCode() int { return 255 }
func (r help255Runner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	return r.base.Run(ctx, path, args, in, limit)
}
func (r help255Runner) RunOutput(ctx context.Context, path string, args []string, in io.Reader, limit int) (adb.Output, error) {
	b, err := r.base.Run(ctx, path, args, in, limit)
	if err == nil && len(args) == 4 && args[2] == "shell" && args[3] == "'pm' 'help'" {
		err = help255Exit{}
	}
	return adb.Output{Stdout: b}, err
}
func TestIndependentStoreHelp255StillRestoresExactOriginal(t *testing.T) {
	for _, original := range []int{0, 1} {
		t.Run(fmt.Sprint(original), func(t *testing.T) {
			f := newLifecycleRunner()
			f.phones["one"].enabled = original
			a := independentStoreWithRunner(t, "one", help255Runner{base: f})
			a.mu.Lock()
			targetID := a.views["one"].Identity
			a.mu.Unlock()
			if err := a.restoreAuthorized(context.Background(), &device.Android{Client: a.client, Serial: "one", Identity: targetID}); err != nil {
				t.Fatal(err)
			}
			f.mu.Lock()
			before := fmt.Sprint(f.phones["one"].writes)
			f.mu.Unlock()
			if before != "[3]" {
				t.Fatal("自動路徑不可啟用手動停用項目", before)
			}
			enableStoreManually(t, a, "one")
			f.mu.Lock()
			writes := append([]int(nil), f.phones["one"].writes...)
			f.mu.Unlock()
			if len(writes) != 2 || writes[0] != 3 || writes[1] != original {
				t.Fatal(writes)
			}
		})
	}
}

func independentStoreWithRunner(t *testing.T, serial string, runner adb.Runner) *Application {
	t.Helper()
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	a.mu.Lock()
	a.client = adb.New("fake-only", runner)
	a.views[serial] = View{Serial: serial, State: "device"}
	a.mu.Unlock()
	if err := a.openDevice(serial); err != nil {
		t.Fatal(err)
	}
	waitView(t, a, serial, func(v View) bool { return !v.InstalledAt.IsZero() })
	if err := a.prepareStore(Command{Kind: "prepare-store-independent", Serial: serial}); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	p := *a.storeConfirmation
	workers := len(a.workers)
	a.mu.Unlock()
	if !p.Independent || p.Game != "" || p.GameSession != "" || p.Connection == "" || workers != 0 {
		t.Fatal(p, workers)
	}
	if err := a.confirmStore(Command{Text: p.Token, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	waitView(t, a, serial, func(v View) bool { return v.Store != nil && v.Store.Enabled == 3 })
	return a
}

func TestIndependentStoreSurvivesMonitoringGameEndAndTabCloseUntilManualEnable(t *testing.T) {
	a, f, serial := independentStoreFixture(t)
	a.mu.Lock()
	connection := a.views[serial].Connection
	op := a.pending[0]
	a.mu.Unlock()
	if !op.Independent() {
		t.Fatal(op)
	}
	if err := a.toggle(serial); err != nil {
		t.Fatal(err)
	}
	v := waitView(t, a, serial, func(v View) bool { return !v.RankingAt.IsZero() })
	if v.Connection != connection || v.Identity.Session == op.Session {
		t.Fatal("RAM 採樣與標籤連線未分離", v.Identity, connection, v.Connection)
	}
	if err := a.gameCommand(Command{Kind: "game-start", Serial: serial, Package: "org.example.game"}); err != nil {
		t.Fatal(err)
	}
	if err := a.gameCommand(Command{Kind: "game-end", Serial: serial}); err != nil {
		t.Fatal("獨立停用不應阻擋遊戲結束", err)
	}
	a.mu.Lock()
	done := a.workers[serial].done
	a.mu.Unlock()
	if err := a.toggle(serial); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("監測未結束")
	}
	f.mu.Lock()
	writes := append([]int(nil), f.phones[serial].writes...)
	f.mu.Unlock()
	if fmt.Sprint(writes) != "[3]" {
		t.Fatal("遊戲或 RAM 監測變更不應還原", writes)
	}
	if err := a.prepareTabClose(serial); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	p := *a.tabConfirmation
	a.mu.Unlock()
	if err := a.confirmTabClose(Command{Text: p.Token, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	v = waitView(t, a, serial, func(v View) bool { return v.BrowseStatus == "closed" || v.BrowseStatus == "close-failed" })
	if v.Opened {
		t.Fatal(v.Error)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if fmt.Sprint(f.phones[serial].writes) != "[3]" || len(f.unexpected) != 0 {
		t.Fatal(f.phones[serial].writes, f.unexpected)
	}
}

func TestIndependentStoreBrowserOnlyExitKeepsManualDisable(t *testing.T) {
	a, f, serial := independentStoreFixture(t)
	a.RequestClose()
	awaitLifecycle(t, a, "手動停用不阻擋正常關閉", func(s Snapshot) bool { return s.Closing != nil && s.Closing.Phase == "ready" })
	f.mu.Lock()
	defer f.mu.Unlock()
	if fmt.Sprint(f.phones[serial].writes) != "[3]" || len(f.unexpected) != 0 {
		t.Fatal(f.phones[serial].writes, f.unexpected)
	}
}

func TestIndependentRestoreConsentDoesNotCrossNewTabConnection(t *testing.T) {
	a, f, serial := independentStoreFixture(t)
	a.mu.Lock()
	v := a.views[serial]
	v.Connection = "new-connection"
	a.views[serial] = v
	target := &device.Android{Client: a.client, Serial: serial, Identity: v.Identity}
	a.mu.Unlock()
	if err := a.restoreAuthorized(context.Background(), target); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	writes := append([]int(nil), f.phones[serial].writes...)
	f.mu.Unlock()
	if fmt.Sprint(writes) != "[3]" {
		t.Fatal("新連線沿用舊同意", writes)
	}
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
	f.mu.Lock()
	defer f.mu.Unlock()
	if fmt.Sprint(f.phones[serial].writes) != "[3 0]" {
		t.Fatal(f.phones[serial].writes)
	}
}

type independentMDNSRunner struct {
	*lifecycleRunner
	mu           sync.Mutex
	disconnected bool
	disconnects  int
}

const independentMDNSSerial = "adb-fixture._adb-tls-connect._tcp"

func (r *independentMDNSRunner) Run(ctx context.Context, exe string, args []string, in io.Reader, limit int) ([]byte, error) {
	switch fmt.Sprint(args) {
	case "[mdns check]":
		return []byte("mdns daemon version 1"), nil
	case "[mdns services]":
		return []byte("adb-fixture _adb-tls-connect._tcp 192.0.2.1:5555"), nil
	case "[devices -l]":
		r.mu.Lock()
		defer r.mu.Unlock()
		out := "List of devices attached\n"
		if !r.disconnected {
			out += independentMDNSSerial + " device model:Fixture\n"
		}
		return []byte(out), nil
	case "[disconnect " + independentMDNSSerial + "]":
		r.lifecycleRunner.mu.Lock()
		restored := fmt.Sprint(r.phones["one"].writes) == "[3]" && r.phones["one"].enabled == 3
		r.lifecycleRunner.mu.Unlock()
		if !restored {
			return nil, fmt.Errorf("斷線不應啟用手動停用的商店")
		}
		r.mu.Lock()
		r.disconnected = true
		r.disconnects++
		r.mu.Unlock()
		return []byte("disconnected " + independentMDNSSerial), nil
	}
	if len(args) == 4 && args[0] == "-s" && args[1] == independentMDNSSerial {
		args = append([]string(nil), args...)
		args[1] = "one"
	}
	return r.lifecycleRunner.Run(ctx, exe, args, in, limit)
}

func TestIndependentStoreRemainsDisabledDuringExactMDNSDisconnect(t *testing.T) {
	f := &independentMDNSRunner{lifecycleRunner: newLifecycleRunner()}
	a := independentStoreWithRunner(t, independentMDNSSerial, f)
	if err := a.prepareTabClose(independentMDNSSerial); err != nil {
		t.Fatal(err)
	}
	awaitLifecycle(t, a, "mDNS 關閉確認", func(s Snapshot) bool { return s.TabConfirmation != nil })
	a.mu.Lock()
	p := *a.tabConfirmation
	a.mu.Unlock()
	if p.Target != independentMDNSSerial {
		t.Fatal(p)
	}
	if err := a.confirmTabClose(Command{Text: p.Token, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	v := waitView(t, a, independentMDNSSerial, func(v View) bool { return v.BrowseStatus == "closed" || v.BrowseStatus == "close-failed" })
	f.mu.Lock()
	disconnects := f.disconnects
	f.mu.Unlock()
	if v.Opened || disconnects != 1 {
		t.Fatal(v.Error, disconnects)
	}
	f.lifecycleRunner.mu.Lock()
	defer f.lifecycleRunner.mu.Unlock()
	if len(f.unexpected) != 0 {
		t.Fatal(f.unexpected)
	}
}
