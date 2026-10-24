package app

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

func TestActiveADBUsesCurrentClientAndKeepsDraftEvidenceSeparate(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	// Only the injected probe runs; no external tool or phone is used.
	a.smoke = false
	a.client = adb.New("active-fixture.exe", nil)
	a.settings.ADB = "saved-but-not-current.exe"
	gate := make(chan struct{})
	defer func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
	}()
	var calls atomic.Int32
	a.toolProbe = func(ctx context.Context, path, kind string) (string, error) {
		if kind != "adb" {
			return "", fmt.Errorf("錯誤工具")
		}
		if path == "draft-fixture.exe" {
			return "draft version", nil
		}
		calls.Add(1)
		if path != "active-fixture.exe" {
			return "", fmt.Errorf("未使用生效路徑")
		}
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 5*time.Second {
			return "", fmt.Errorf("偵測沒有五秒上限")
		}
		<-gate
		return "active version", nil
	}
	a.publish()
	key := a.activeADBKey
	if err = a.checkActiveADB("old-key"); err != nil {
		t.Fatal(err)
	}
	if err = a.checkActiveADB(key); err != nil {
		t.Fatal(err)
	}
	if err = a.checkActiveADB(key); err != nil {
		t.Fatal(err)
	}
	if err = a.checkTool("adb", "draft-fixture.exe"); err != nil {
		t.Fatal(err)
	}
	awaitLifecycle(t, a, "草稿偵測", func(s Snapshot) bool { return s.ToolChecks["adb"].Status == "ready" })
	close(gate)
	s := awaitLifecycle(t, a, "生效工具偵測", func(s Snapshot) bool { return s.ActiveADB.Status == "ready" })
	if calls.Load() != 1 || s.ActiveADB.Path != "active-fixture.exe" || s.ActiveADB.Version != "active version" || s.ToolChecks["adb"].Version != "draft version" || s.Settings.ADB != "saved-but-not-current.exe" || len(s.Devices) != 0 {
		t.Fatal(s.ActiveADB, s.ToolChecks, calls.Load())
	}
}

func TestActiveADBReplacementDiscardsLateResultAndOldRequest(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.smoke = false
	a.client = adb.New("old.exe", nil)
	gate, entered := make(chan struct{}), make(chan struct{}, 1)
	defer func() {
		select {
		case <-gate:
		default:
			close(gate)
		}
	}()
	a.toolProbe = func(_ context.Context, path, _ string) (string, error) {
		if path == "old.exe" {
			entered <- struct{}{}
			<-gate
			return "old version", nil
		}
		return "new version", nil
	}
	a.publish()
	oldKey := a.activeADBKey
	if err = a.checkActiveADB(oldKey); err != nil {
		t.Fatal(err)
	}
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("偵測未開始")
	}
	a.mu.Lock()
	a.client = adb.New("new.exe", nil)
	a.mu.Unlock()
	a.publish()
	newKey := a.activeADBKey
	if newKey == oldKey {
		t.Fatal("新工具沿用舊請求")
	}
	if err = a.checkActiveADB(oldKey); err != nil {
		t.Fatal(err)
	}
	if err = a.checkActiveADB(newKey); err != nil {
		t.Fatal(err)
	}
	awaitLifecycle(t, a, "新工具", func(s Snapshot) bool { return s.ActiveADB.Version == "new version" })
	close(gate)
	a.cancel()
	a.wg.Wait()
	a.mu.Lock()
	check := a.activeADB
	a.mu.Unlock()
	if check.Path != "new.exe" || check.Version != "new version" {
		t.Fatal("晚到結果覆蓋新工具", check)
	}
}

func TestActiveADBSmokeNeverExecutesProbe(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.toolProbe = func(context.Context, string, string) (string, error) {
		t.Error("隔離驗證執行了工具")
		return "", nil
	}
	if err = a.command(Command{Kind: "check-active-adb", RequestID: a.activeADBKey}); err != nil {
		t.Fatal(err)
	}
	s := awaitLifecycle(t, a, "隔離偵測", func(s Snapshot) bool { return s.ActiveADB.Status == "skipped" })
	if s.ActiveADB.Version != "" || s.ActiveADB.At.IsZero() {
		t.Fatal(s.ActiveADB)
	}
}

func TestActiveADBFailureAndClosingDoNotLeaveRunning(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.smoke = false
	a.toolProbe = func(context.Context, string, string) (string, error) {
		return "", fmt.Errorf("路徑沒有工具檔案")
	}
	if err = a.checkActiveADB(a.activeADBKey); err != nil {
		t.Fatal(err)
	}
	awaitLifecycle(t, a, "工具不存在", func(s Snapshot) bool { return s.ActiveADB.Status == "failed" })
	a.toolProbe = func(ctx context.Context, _, _ string) (string, error) { <-ctx.Done(); return "", ctx.Err() }
	if err = a.checkActiveADB(a.activeADBKey); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.closing = &ClosingState{Phase: "blocked"}
	a.activeADBCancel()
	a.mu.Unlock()
	awaitLifecycle(t, a, "關閉取消", func(s Snapshot) bool { return s.ActiveADB.Status == "canceled" })
	a.mu.Lock()
	a.closing = nil
	a.mu.Unlock()
	a.toolProbe = func(context.Context, string, string) (string, error) { return "retried", nil }
	if err = a.checkActiveADB(a.activeADBKey); err != nil {
		t.Fatal(err)
	}
	awaitLifecycle(t, a, "返回重新偵測", func(s Snapshot) bool { return s.ActiveADB.Version == "retried" })
}
