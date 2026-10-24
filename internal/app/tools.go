package app

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/tooling"
)

type ToolConfirmation struct {
	Token, Kind, Name, Version, URL, SHA256, LicenseURL, Directory, PreviousPath string
	Expires                                                                      time.Time
	Spec                                                                         tooling.Spec
	Root                                                                         string
}

type ToolDownload struct {
	ID, Kind, Name, Version, Status, Phase, Path, Detail string
	Bytes, Total                                         int64
	Activated                                            bool
}

type toolInstaller interface {
	Install(context.Context, string, tooling.Spec, func(tooling.Progress)) (tooling.Result, error)
}

type toolResult struct {
	id, previous string
	result       tooling.Result
	err          error
	spec         *tooling.Spec
	root         string
}

func (a *Application) toolPathLocked(kind string) string {
	if kind == "adb" {
		return a.settings.ADB
	}
	return ""
}

func (a *Application) confirmTool(c Command) error {
	a.mu.Lock()
	p := a.toolConfirmation
	a.toolConfirmation = nil // Confirmation is single use, even when rejected.
	if p == nil || c.Text != p.Token || !c.Confirmed || !time.Now().Before(p.Expires) || a.closing != nil || a.ctx.Err() != nil || a.toolCancel != nil {
		a.mu.Unlock()
		return fmt.Errorf("工具下載當次確認失效")
	}
	if p.PreviousPath != a.toolPathLocked(p.Kind) {
		a.mu.Unlock()
		return fmt.Errorf("工具設定已變更，請重新確認下載")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	a.toolCancel = cancel
	a.toolDownload = &ToolDownload{ID: p.Token, Kind: p.Kind, Name: p.Name, Version: p.Version, Status: "running", Phase: "準備下載"}
	a.message = "開始從 Google 官方來源下載；不變更系統 PATH 或手機"
	installer := a.toolInstaller
	if installer == nil {
		installer = tooling.Installer{}
	}
	if a.toolResults == nil {
		a.toolResults = make(chan toolResult, 1)
	}
	a.wg.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		defer cancel()
		result, err := installer.Install(ctx, p.Root, p.Spec, func(progress tooling.Progress) {
			a.mu.Lock()
			if a.toolDownload != nil && a.toolDownload.ID == p.Token && a.toolDownload.Status == "running" {
				a.toolDownload.Phase, a.toolDownload.Bytes, a.toolDownload.Total = progress.Phase, progress.Bytes, progress.Total
			}
			a.mu.Unlock()
			a.publish()
		})
		if err == nil {
			err = ctx.Err()
		}
		select {
		case a.toolResults <- toolResult{id: p.Token, previous: p.PreviousPath, result: result, err: err}:
		case <-a.ctx.Done():
		}
	}()
	return nil
}

func (a *Application) cancelToolDownload() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.toolCancel != nil {
		a.toolCancel()
		a.toolDownload.Status, a.toolDownload.Phase = "canceling", "正在取消，不啟用工具"
	}
}

func (a *Application) finishToolDownload(r toolResult) error {
	if r.spec != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.toolDownload == nil || a.toolDownload.ID != r.id {
			return nil
		}
		canceled := a.toolDownload.Status == "canceling" || a.closing != nil || a.ctx.Err() != nil
		if a.toolCancel != nil {
			a.toolCancel()
			a.toolCancel = nil
		}
		if canceled {
			a.toolDownload.Status, a.toolDownload.Phase = "canceled", "已取消版本查詢"
			return nil
		}
		if r.err != nil {
			a.toolDownload.Status, a.toolDownload.Phase, a.toolDownload.Detail = "failed", "版本查詢失敗", r.err.Error()
			return r.err
		}
		s := *r.spec
		a.toolDownload = nil
		a.stopConfirmation, a.storeConfirmation, a.wirelessConfirmation = nil, nil, nil
		a.toolConfirmation = &ToolConfirmation{Token: r.id, Kind: s.Kind, Name: s.Name, Version: s.Version, URL: s.URL, SHA256: s.SHA256, LicenseURL: s.LicenseURL, Directory: filepath.Join(r.root, s.Kind), Root: r.root, Spec: s, PreviousPath: r.previous, Expires: time.Now().Add(5 * time.Minute)}
		a.message = "已查到官方最新穩定版；確認條款後才下載封裝"
		return nil
	}
	activeGame := false
	if a.games != nil {
		for _, s := range a.games.Snapshot() {
			activeGame = activeGame || (s.Current != nil && s.Current.Status == "active")
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	d := a.toolDownload
	if d == nil || d.ID != r.id {
		return nil
	}
	canceled := d.Status == "canceling" || a.closing != nil || a.ctx.Err() != nil
	if a.toolCancel != nil {
		a.toolCancel()
		a.toolCancel = nil
	}
	d.Path = r.result.Path
	if canceled {
		d.Status, d.Phase, d.Detail = "canceled", "已取消", "未變更工具設定；若已完成驗證，完整檔案會保留在上列路徑"
		a.message = "工具下載已取消，未變更工具設定"
		return nil
	}
	if r.err != nil {
		d.Status, d.Phase, d.Detail = "failed", "下載或驗證失敗", r.err.Error()
		return fmt.Errorf("工具下載未啟用：%w", r.err)
	}
	d.Status, d.Phase = "complete", "下載與版本驗證完成"
	if a.toolPathLocked(d.Kind) != r.previous || (d.Kind == "adb" && (activeGame || len(a.pending) != 0)) {
		d.Detail = "工具設定已變更，或仍有遊戲／待復原作業；保留新工具但不切換，稍後可選取上列路徑"
		a.message = d.Detail
		return nil
	}
	next := a.settings
	if d.Kind == "adb" {
		next.ADB = d.Path
	} else {
		return fmt.Errorf("不支援的工具")
	}
	if err := a.saveSettingsLocked(next); err != nil {
		d.Detail = "檔案已保留，但設定保存失敗，未啟用新工具"
		return err
	}
	if d.Kind == "adb" {
		a.invalidateBrowsersLocked("ADB 已更換，請重新開啟裝置並核對身分")
		for serial, w := range a.workers {
			w.cancel()
			delete(a.workers, serial)
			v := a.views[serial]
			v.Selected, v.Root, v.Preparation = false, nil, nil
			v.AutomationMode, v.AutomationReason = "observe", "ADB 已更換，請重新選取監測"
			v.Error = "舊連線已停止，最後數值不作自動決策"
			a.views[serial] = v
		}
		a.stopConfirmation, a.storeConfirmation, a.wirelessConfirmation = nil, nil, nil
		a.storeAuthorizations = map[string]bool{}
		a.resumeBlocked = true
		a.client = adb.New(d.Path, nil)
	}
	a.settings = next
	d.Activated = true
	d.Detail = "已驗證並保存工具路徑；不變更系統 PATH，也不覆寫舊工具"
	if d.Kind == "adb" {
		d.Detail += "；監測及副作用授權已撤銷，請重新選取監測"
	}
	a.message = d.Detail
	return nil
}
