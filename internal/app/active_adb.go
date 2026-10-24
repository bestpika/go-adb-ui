package app

import (
	"context"
	"time"

	"github.com/bestpika/go-adb-ui/internal/playstore"
)

// Active-tool evidence never shares the editable draft's result or authority.
func (a *Application) syncActiveADBLocked() {
	if a.activeADBClient == a.client && a.activeADBKey != "" {
		return
	}
	if a.activeADBCancel != nil {
		a.activeADBCancel()
	}
	a.activeADBClient, a.activeADBKey = a.client, playstore.NewID()
	a.activeADBCancel = nil
	path := ""
	if a.client != nil {
		path = a.client.Path
	}
	a.activeADB = ToolCheck{Path: path, Status: "pending", Detail: "尚未偵測生效中的 ADB"}
}

func (a *Application) checkActiveADB(key string) error {
	a.mu.Lock()
	a.syncActiveADBLocked()
	if key == "" || key != a.activeADBKey || a.closing != nil || a.ctx.Err() != nil || a.activeADB.Status == "running" {
		a.mu.Unlock()
		return nil
	}
	check := ToolCheck{ID: playstore.NewID(), Path: a.activeADB.Path, Status: "running", Detail: "正在偵測生效中的 ADB 檔案與版本"}
	if a.smoke {
		check.Status, check.Detail, check.At = "skipped", "隔離 GUI 驗證不執行工具偵測", time.Now()
		a.activeADB = check
		a.mu.Unlock()
		a.publish()
		return nil
	}
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	a.activeADB, a.activeADBCancel = check, cancel
	client := a.client
	probe := a.toolProbe
	if probe == nil {
		probe = probeTool
	}
	a.wg.Add(1)
	a.mu.Unlock()
	a.publish()
	go func() {
		defer a.wg.Done()
		defer cancel()
		version, err := probe(ctx, check.Path, "adb")
		if err == nil {
			err = ctx.Err()
		}
		check.At = time.Now()
		check.Status, check.Version, check.Detail = "ready", version, "生效中的 ADB 可使用；僅核對本機檔案與版本，未連接手機"
		if err != nil {
			check.Status, check.Version, check.Detail = "failed", "", "未找到可用的 ADB："+safeError(err)
		}
		a.mu.Lock()
		if a.activeADBKey == key && a.client == client && a.activeADB.ID == check.ID {
			a.activeADBCancel = nil
			if a.closing != nil || a.ctx.Err() != nil {
				check.Status, check.Version, check.Detail = "canceled", "", "偵測已取消；返回設定的連線分類時會重新偵測"
			}
			a.activeADB = check
		}
		a.mu.Unlock()
		a.publish()
	}()
	return nil
}
