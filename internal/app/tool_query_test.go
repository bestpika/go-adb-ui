package app

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/tooling"
)

func TestLatestQueryConfirmationPinsRootAndVersion(t *testing.T) {
	a := toolFixture(t)
	root := a.settings.ToolsDirectory
	spec, _ := tooling.Lookup("adb")
	spec.Version = "38.0.1"
	spec.Algorithm = "SHA-256"
	spec.Checksum = spec.SHA256
	a.toolResolver = func(context.Context, string) (tooling.Spec, error) { return spec, nil }
	if err := a.queryTool("adb"); err != nil {
		t.Fatal(err)
	}
	a.settings.ToolsDirectory = filepath.Join(t.TempDir(), "其他工具")
	select {
	case result := <-a.toolResults:
		if err := a.finishToolDownload(result); err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("版本查詢阻塞")
	}
	p := a.toolConfirmation
	if p == nil || p.Root != root || p.Spec.Version != spec.Version {
		t.Fatal("確認不是原查詢快照", p)
	}
	a.toolInstaller = installFunc(func(_ context.Context, dir string, s tooling.Spec, _ func(tooling.Progress)) (tooling.Result, error) {
		if dir != root || s.Version != spec.Version {
			t.Error("確認後更換版本或目錄")
		}
		return tooling.Result{}, fmt.Errorf("離線測試")
	})
	if err := a.confirmTool(Command{Text: p.Token, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	a.wg.Wait()
}

func TestLatestQueryFailureNeverFallsBack(t *testing.T) {
	a := toolFixture(t)
	a.toolResolver = func(context.Context, string) (tooling.Spec, error) {
		return tooling.Spec{}, fmt.Errorf("官方資料不可用")
	}
	if err := a.queryTool("adb"); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-a.toolResults:
		if a.finishToolDownload(result) == nil {
			t.Fatal("失敗未回報")
		}
	case <-time.After(time.Second):
		t.Fatal("查詢阻塞")
	}
	if a.toolConfirmation != nil || a.settings.ADB != "old-adb.exe" || a.toolDownload.Status != "failed" {
		t.Fatal("失敗退舊版本或更改路徑")
	}
}
