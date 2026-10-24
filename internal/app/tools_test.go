package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/automation"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/tooling"
)

type installFunc func(context.Context, string, tooling.Spec, func(tooling.Progress)) (tooling.Result, error)

// 固定離線測試資料，不查詢 Google 或啟動真實工具。
func (a *Application) prepareTool(kind string) error {
	s, err := tooling.Lookup(kind)
	if err != nil {
		return err
	}
	root, err := a.settings.ToolDirectory()
	if err != nil {
		return err
	}
	a.toolConfirmation = &ToolConfirmation{Token: playstore.NewID(), Kind: kind, Name: s.Name, Version: s.Version, URL: s.URL, SHA256: s.SHA256, LicenseURL: s.LicenseURL, Directory: filepath.Join(root, kind), Root: root, Spec: s, PreviousPath: a.toolPathLocked(kind), Expires: time.Now().Add(time.Minute)}
	return nil
}

func (f installFunc) Install(ctx context.Context, directory string, s tooling.Spec, p func(tooling.Progress)) (tooling.Result, error) {
	return f(ctx, directory, s, p)
}

func toolFixture(t *testing.T) *Application {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	a := &Application{ctx: ctx, cancel: cancel, directory: t.TempDir(), settings: config.Default(), executor: &automation.Executor{}, views: map[string]View{}, workers: map[string]worker{}, Updates: make(chan Snapshot, 1), toolResults: make(chan toolResult, 1)}
	a.settings.ADB = "old-adb.exe"
	a.settings.ToolsDirectory = t.TempDir()
	return a
}

func TestToolConfirmationRequiredSingleUseAndFixed(t *testing.T) {
	for _, mode := range []string{"no-consent", "token", "expired", "changed", "valid"} {
		t.Run(mode, func(t *testing.T) {
			a := toolFixture(t)
			calls := 0
			a.toolInstaller = installFunc(func(ctx context.Context, directory string, s tooling.Spec, p func(tooling.Progress)) (tooling.Result, error) {
				calls++
				return tooling.Result{}, fmt.Errorf("測試不下載")
			})
			if err := a.prepareTool("other"); err == nil {
				t.Fatal("任意工具")
			}
			if err := a.prepareTool("adb"); err != nil {
				t.Fatal(err)
			}
			p := *a.toolConfirmation
			if p.URL == "" || len(p.SHA256) != 64 || p.PreviousPath != "old-adb.exe" {
				t.Fatal(p)
			}
			c := Command{Text: p.Token, Confirmed: true}
			switch mode {
			case "no-consent":
				c.Confirmed = false
			case "token":
				c.Text = "other"
			case "expired":
				a.toolConfirmation.Expires = time.Now().Add(-time.Second)
			case "changed":
				a.settings.ADB = "changed.exe"
			}
			err := a.confirmTool(c)
			if (err == nil) != (mode == "valid") {
				t.Fatal(mode, err)
			}
			if a.toolConfirmation != nil {
				t.Fatal("確認未失效")
			}
			if err := a.confirmTool(c); err == nil {
				t.Fatal("可重播確認")
			}
			a.wg.Wait()
			if (calls == 1) != (mode == "valid") {
				t.Fatal("未經同意下載", calls)
			}
		})
	}
}

func TestToolActivationPersistsAndRevokesADBOnly(t *testing.T) {
	for _, kind := range []string{"adb"} {
		t.Run(kind, func(t *testing.T) {
			a := toolFixture(t)
			ctx, cancel := context.WithCancel(a.ctx)
			defer cancel()
			a.workers["fake"] = worker{ctx: ctx, cancel: cancel}
			a.views["fake"] = View{Selected: true}
			a.storeAuthorizations = map[string]bool{"old": true}
			a.stopConfirmation = &StopConfirmation{Token: "old"}
			a.toolDownload = &ToolDownload{ID: "new", Kind: kind, Status: "running"}
			old := a.toolPathLocked(kind)
			path := filepath.Join(a.directory, kind+".exe")
			if err := a.finishToolDownload(toolResult{id: "new", previous: old, result: tooling.Result{Path: path}}); err != nil {
				t.Fatal(err)
			}
			saved, err := config.Load(filepath.Join(a.directory, "settings.json"))
			if err != nil || !a.toolDownload.Activated || a.toolPathLocked(kind) != path {
				t.Fatal(saved, err, a.toolDownload)
			}
			if kind == "adb" {
				if saved.ADB != path || ctx.Err() == nil || len(a.workers) != 0 || a.views["fake"].Selected || len(a.storeAuthorizations) != 0 || a.stopConfirmation != nil || !a.resumeBlocked {
					t.Fatal("ADB 授權未撤銷")
				}
			}
		})
	}
}

func TestToolCompletionNeverOverridesChangedOrUnsafeState(t *testing.T) {
	for _, mode := range []string{"changed", "pending", "closing", "canceling", "error", "save-error", "stale"} {
		t.Run(mode, func(t *testing.T) {
			a := toolFixture(t)
			a.toolDownload = &ToolDownload{ID: "new", Kind: "adb", Status: "running"}
			r := toolResult{id: "new", previous: a.settings.ADB, result: tooling.Result{Path: filepath.Join(a.directory, "new-adb.exe")}}
			switch mode {
			case "changed":
				a.settings.ADB = "changed.exe"
			case "pending":
				a.pending = []playstore.Operation{{ID: "unfinished"}}
			case "closing":
				a.closing = &ClosingState{Phase: "restoring"}
			case "canceling":
				a.toolDownload.Status = "canceling"
			case "error":
				r.err = fmt.Errorf("SHA-256 不符")
			case "save-error":
				if err := os.Mkdir(filepath.Join(a.directory, "settings.json"), 0700); err != nil {
					t.Fatal(err)
				}
			case "stale":
				r.id = "older"
			}
			old := a.settings.ADB
			err := a.finishToolDownload(r)
			if a.settings.ADB != old || a.toolDownload.Activated {
				t.Fatal("不安全啟用", a.toolDownload)
			}
			if (err != nil) != (mode == "error" || mode == "save-error") {
				t.Fatal(mode, err)
			}
		})
	}
}

func TestToolCompletionKeepsActiveGame(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err := a.games.Start(context.Background(), "fake", 0, "session", "org.example.game"); err != nil {
		t.Fatal(err)
	}
	a.toolDownload = &ToolDownload{ID: "new", Kind: "adb", Status: "running"}
	old := a.settings.ADB
	if err := a.finishToolDownload(toolResult{id: "new", previous: old, result: tooling.Result{Path: "new-adb.exe"}}); err != nil {
		t.Fatal(err)
	}
	if a.settings.ADB != old || a.toolDownload.Activated || a.toolDownload.Path == "" {
		t.Fatal("影響遊戲或遺失下載路徑")
	}
}

func TestToolDownloadBackgroundCancellationAndClose(t *testing.T) {
	for _, closeWindow := range []bool{false, true} {
		t.Run(fmt.Sprint(closeWindow), func(t *testing.T) {
			a, err := Open(t.TempDir(), false)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			started := make(chan struct{})
			a.toolResolver = func(_ context.Context, kind string) (tooling.Spec, error) { return tooling.Lookup(kind) }
			a.toolInstaller = installFunc(func(ctx context.Context, directory string, s tooling.Spec, p func(tooling.Progress)) (tooling.Result, error) {
				p(tooling.Progress{Phase: "下載中", Bytes: 5, Total: 10})
				close(started)
				<-ctx.Done()
				return tooling.Result{}, ctx.Err()
			})
			if !a.Send(Command{Kind: "prepare-tool", Text: "adb"}) {
				t.Fatal("佇列滿")
			}
			var token string
			deadline := time.After(5 * time.Second)
			for token == "" {
				select {
				case s := <-a.Updates:
					if s.ToolConfirmation != nil {
						token = s.ToolConfirmation.Token
					}
				case <-deadline:
					t.Fatal("未準備確認")
				}
			}
			a.Send(Command{Kind: "confirm-tool", Text: token, Confirmed: true})
			select {
			case <-started:
			case <-deadline:
				t.Fatal("背景下載未開始")
			}
			if closeWindow {
				a.RequestClose()
			} else {
				a.Send(Command{Kind: "cancel-tool-download"})
			}
			for {
				select {
				case s := <-a.Updates:
					if s.ToolDownload != nil && s.ToolDownload.Status == "canceled" {
						if s.ToolDownload.Activated {
							t.Fatal("取消仍啟用")
						}
						return
					}
				case <-deadline:
					t.Fatal("取消／關閉被背景下載阻塞")
				}
			}
		})
	}
}
