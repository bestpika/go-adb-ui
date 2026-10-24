package app

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
)

type RebuildConfirmation struct {
	Token   string
	Expires time.Time
}

func (a *Application) prepareRebuild() error {
	if !a.databaseFailed() {
		return fmt.Errorf("資料庫沒有故障，不需要重建")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.maintenanceCancel != nil {
		return fmt.Errorf("請先等資料庫整理結束")
	}
	for _, v := range a.views {
		if v.BrowseStatus == "closing" {
			return fmt.Errorf("請先等裝置關閉工作結束")
		}
	}
	a.tabCloseQueryID++
	a.tabConfirmation, a.stopConfirmation, a.storeConfirmation = nil, nil, nil
	a.toolConfirmation, a.wirelessConfirmation = nil, nil
	a.rebuildConfirmation = &RebuildConfirmation{Token: playstore.NewID(), Expires: time.Now().Add(time.Minute)}
	return nil
}

func (a *Application) confirmRebuild(c Command) error {
	a.mu.Lock()
	p := a.rebuildConfirmation
	a.rebuildConfirmation = nil
	if p == nil || c.Text != p.Token || !c.Confirmed || !time.Now().Before(p.Expires) || a.rebuilding || a.restartRequired {
		a.mu.Unlock()
		return fmt.Errorf("重建確認已失效，未更動資料庫")
	}
	a.rebuilding = true
	a.resumeBlocked = true
	a.executor.Emergency.Store(true)
	a.storeAuthorizations = map[string]bool{}
	for serial, w := range a.workers {
		w.cancel()
		v := a.views[serial]
		v.Selected, v.AutomationMode = false, "observe"
		a.views[serial] = v
	}
	for _, w := range a.browsers {
		w.cancel()
	}
	for _, cancel := range a.catalogCancels {
		cancel()
	}
	if a.nameCancel != nil {
		a.nameCancel()
	}
	if a.discoveryCancel != nil {
		a.discoveryCancel()
	}
	if a.activeADBCancel != nil {
		a.activeADBCancel()
	}
	if a.serviceConnectCancel != nil {
		a.serviceConnectCancel()
	}
	if a.toolCancel != nil {
		a.toolCancel()
	}
	a.message = "正在清除資料庫並建立空白新庫…"
	a.wg.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		var err error
		if a.db != nil {
			err = a.db.Close()
		}
		if err == nil {
			err = store.Rebuild(filepath.Join(a.directory, "history.db"))
		}
		a.mu.Lock()
		a.rebuilding, a.restartRequired = false, true
		if err == nil {
			a.message = "資料庫已清空重建，請重新啟動程式。"
		} else {
			a.message = "資料庫重建失敗，請重新啟動後重試：" + safeError(err)
		}
		a.mu.Unlock()
		if err != nil {
			slog.Error("資料庫重建失敗", "錯誤", safeError(err))
		}
		a.publish()
	}()
	return nil
}
