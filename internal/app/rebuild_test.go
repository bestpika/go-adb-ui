package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func TestRebuildClearsDatabaseWithoutBackupOrPersistentRestrictions(t *testing.T) {
	dir := t.TempDir()
	original := []byte("這不是 SQLite，重建時清除")
	if err := os.WriteFile(filepath.Join(dir, "history.db"), original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "recovery"), 0700); err != nil {
		t.Fatal(err)
	}
	recoveryPath := filepath.Join(dir, "recovery", "keep-evidence.txt")
	if err := os.WriteFile(recoveryPath, []byte("不可刪除"), 0600); err != nil {
		t.Fatal(err)
	}
	settingsPath := filepath.Join(dir, "settings.json")
	if err := config.Save(settingsPath, config.Default()); err != nil {
		t.Fatal(err)
	}
	settings, err := os.ReadFile(settingsPath)
	if err != nil {
		t.Fatal(err)
	}
	a, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if !a.databaseFailed() {
		t.Fatal("損毀未進入救援")
	}
	if err := a.confirmRebuild(Command{Confirmed: true}); err == nil {
		t.Fatal("無確認即重建")
	}
	if err := a.prepareRebuild(); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	proof := *a.rebuildConfirmation
	a.mu.Unlock()
	if err := a.confirmRebuild(Command{Text: proof.Token, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	waitRebuild(t, a)
	backups, err := filepath.Glob(filepath.Join(dir, "history-backup-*"))
	if err != nil || len(backups) != 0 {
		t.Fatal(backups, err)
	}
	for _, marker := range []string{"rebuild-safety.json", "rebuild-incomplete"} {
		if _, err := os.Stat(filepath.Join(dir, marker)); !os.IsNotExist(err) {
			t.Fatal("不應寫入重建鎖定標記", marker, err)
		}
	}
	if b, err := os.ReadFile(settingsPath); err != nil || !bytes.Equal(b, settings) {
		t.Fatal("設定被變更", err)
	}
	if b, err := os.ReadFile(recoveryPath); err != nil || string(b) != "不可刪除" {
		t.Fatal("復原證據遺失", err)
	}
	a.RequestClose()
	a.mu.Lock()
	ready := a.closing != nil && a.closing.Phase == "ready"
	a.mu.Unlock()
	if !ready {
		t.Fatal("重建後應可直接離開並重新啟動")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if reopened.databaseFailed() || reopened.executor.Emergency.Load() {
		t.Fatal("重建後不應持續鎖定功能")
	}
	if err := reopened.db.Put(context.Background(), "test", "history-writable", true); err != nil {
		t.Fatal(err)
	}
	if err := reopened.prepareRebuild(); err == nil {
		t.Fatal("健康新庫不應重建")
	}
	assertRebuildOperationsAvailable(t, reopened)
}

func TestExistingRebuildMarkersDoNotBlockOpenOrRetry(t *testing.T) {
	for _, broken := range []bool{false, true} {
		t.Run(fmt.Sprint(broken), func(t *testing.T) {
			dir := t.TempDir()
			for _, marker := range []string{"rebuild-safety.json", "rebuild-incomplete"} {
				if err := os.WriteFile(filepath.Join(dir, marker), []byte("ignored"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if broken {
				if err := os.WriteFile(filepath.Join(dir, "history.db"), []byte("損毀資料庫"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			a, err := Open(dir, true)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			if a.databaseFailed() != broken {
				t.Fatal("標記不應影響開庫結果")
			}
			if broken {
				if err := a.prepareRebuild(); err != nil {
					t.Fatal("標記不應阻止重試", err)
				}
				a.mu.Lock()
				proof := *a.rebuildConfirmation
				a.mu.Unlock()
				if err := a.confirmRebuild(Command{Text: proof.Token, Confirmed: true}); err != nil {
					t.Fatal(err)
				}
				waitRebuild(t, a)
				if err := a.Close(); err != nil {
					t.Fatal(err)
				}
				reopened, err := Open(dir, true)
				if err != nil {
					t.Fatal(err)
				}
				defer reopened.Close()
				if reopened.databaseFailed() || reopened.executor.Emergency.Load() {
					t.Fatal("既有標記不應鎖定重建後的資料庫")
				}
			} else {
				if a.executor.Emergency.Load() {
					t.Fatal("標記不應鎖定功能")
				}
				assertRebuildOperationsAvailable(t, a)
			}
			for _, marker := range []string{"rebuild-safety.json", "rebuild-incomplete"} {
				if b, err := os.ReadFile(filepath.Join(dir, marker)); err != nil || string(b) != "ignored" {
					t.Fatal("既有檔案應保持不動", marker, err)
				}
			}
		})
	}
}

func waitRebuild(t *testing.T, a *Application) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		a.mu.Lock()
		ready, busy := a.restartRequired, a.rebuilding
		a.mu.Unlock()
		if ready && !busy {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("重建逾時")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func assertRebuildOperationsAvailable(t *testing.T, a *Application) {
	t.Helper()
	f := &ruleRunner{}
	target := &device.Android{Serial: "fake", Client: adb.New("fake-only", f)}
	var err error
	target.Identity, err = target.ReadIdentity(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	target.Identity.Session = "session"
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	a.mu.Lock()
	a.client = target.Client
	a.views[target.Serial] = View{Serial: target.Serial, Identity: target.Identity, Opened: true, Connection: "connection"}
	a.workers[target.Serial] = worker{ctx: ctx, cancel: cancel, android: target, auto: newAutoRuntime()}
	a.mu.Unlock()
	if err := a.ruleCommand(Command{Kind: "rule-mode", Serial: target.Serial, Text: "armed", Confirmed: true}); err != nil {
		t.Fatal("無法啟用規則", err)
	}
	if err := a.prepareStop(Command{Serial: target.Serial, Package: "org.example.small"}); err != nil {
		t.Fatal("無法確認停止 App", err)
	}
	a.mu.Lock()
	proof := *a.stopConfirmation
	a.mu.Unlock()
	if err := a.confirmStop(Command{Text: proof.Token, Confirmed: true}); err != nil || len(f.sent) != 1 {
		t.Fatal("無法停止 App", err, f.sent)
	}
	id := target.Identity
	if err := a.games.Start(ctx, id.ID, id.User, id.Session, "org.game"); err != nil {
		t.Fatal(err)
	}
	states := a.games.Snapshot()
	if len(states) != 1 {
		t.Fatal(states)
	}
	if err := a.storeDisableGuard(target, states[0].Current.ID); err != nil {
		t.Fatal("商店停用被重建限制", err)
	}
}

func TestTabCloseDatabaseFailureReportsStepAndKeepsRecoveryContext(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	serial := "192.0.2.1:5555"
	f := &catalogRunner{}
	a.mu.Lock()
	a.client = adb.New("fake", f)
	a.views[serial] = View{Serial: serial, State: "device"}
	a.mu.Unlock()
	if err := a.openDevice(serial); err != nil {
		t.Fatal(err)
	}
	waitView(t, a, serial, func(v View) bool { return !v.InstalledAt.IsZero() })
	a.databaseFault(fmt.Errorf("no such table: records"))
	if err := a.prepareTabClose(serial); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	proof := *a.tabConfirmation
	a.mu.Unlock()
	if err := a.confirmTabClose(Command{Text: proof.Token, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	v := waitView(t, a, serial, func(v View) bool { return v.BrowseStatus == "close-failed" })
	if !strings.Contains(v.Error, "核對必要商店復原") {
		t.Fatal(v.Error)
	}
	if _, _, err := a.readTarget(serial); err != nil {
		t.Fatal("復原入口遭刪除", err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, cmd := range f.commands {
		if strings.HasPrefix(cmd, "disconnect") {
			t.Fatal("尚未通過復原不得斷線")
		}
	}
}

func TestSafeErrorRedactsPairingCodeAndBoundsMessage(t *testing.T) {
	s := safeError(fmt.Errorf("配對碼 123456\n%s", strings.Repeat("錯", 1000)))
	if strings.Contains(s, "123456") || strings.Contains(s, "\n") || len([]rune(s)) > 769 {
		t.Fatal(s)
	}
}
