package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bestpika/go-adb-ui/internal/store"
)

// CancelMaintenance is safe from the UI goroutine, even while the command loop
// waits for SQLite. Cancellation never retries or deletes evidence.
func (a *Application) CancelMaintenance() {
	a.mu.Lock()
	if a.maintenanceCancel != nil {
		a.maintenanceCancel()
	}
	a.mu.Unlock()
}

func (a *Application) reclaim(c Command) error {
	if !c.Confirmed {
		return fmt.Errorf("整理須明確同意停止監測及撤銷授權")
	}
	if a.databaseFailed() {
		return fmt.Errorf("救援模式不整理資料庫")
	}
	for _, s := range a.games.Snapshot() {
		if s.Current != nil && s.Current.Status == "active" {
			return fmt.Errorf("請先結束遊戲工作階段")
		}
	}
	a.mu.Lock()
	if a.closing != nil || len(a.pending) != 0 {
		a.mu.Unlock()
		return fmt.Errorf("請先處理待復原及關閉流程")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	a.maintenanceCancel = cancel
	for serial, w := range a.workers {
		w.cancel()
		delete(a.workers, serial)
		v := a.views[serial]
		v.Selected = false
		v.Root = nil
		v.AutomationMode = "observe"
		v.Error = "整理期間已停止；請重新選取監測"
		a.views[serial] = v
	}
	a.resumeBlocked = true
	a.stopConfirmation, a.storeConfirmation, a.wirelessConfirmation = nil, nil, nil
	a.storeAuthorizations = map[string]bool{}
	a.message = "正在整理資料庫，最多 20 秒；可取消，不刪除稽核或復原證據"
	a.mu.Unlock()
	a.publish()
	defer func() { cancel(); a.mu.Lock(); a.maintenanceCancel = nil; a.mu.Unlock(); a.publish() }()
	before, after, err := a.db.Reclaim(ctx)
	if err != nil {
		if !errors.Is(err, store.ErrMaintenanceUnavailable) {
			a.databaseFault(err)
		}
		return fmt.Errorf("整理未完成，未自動重試：%w", err)
	}
	a.mu.Lock()
	a.message = fmt.Sprintf("整理完成：%.1f → %.1f MiB；保留全部有效資料、稽核與復原紀錄，請重新選取監測", float64(before)/(1<<20), float64(after)/(1<<20))
	a.mu.Unlock()
	return nil
}
