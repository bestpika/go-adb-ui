package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/automation"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

type StopConfirmation struct {
	Token, Serial, Device, Session, Package, Name, Install string
	User                                                   int
	Foreground, Protected                                  bool
	Preparation                                            bool
	Client                                                 *adb.Client
	Connection                                             string
	Expires                                                time.Time
}

func (a *Application) stopTarget(serial string) (*device.Android, context.Context, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	w, ok := a.workers[serial]
	v := a.views[serial]
	if !ok || v.Identity.Session == "" || w.ctx.Err() != nil {
		return nil, nil, fmt.Errorf("請先監測並核對裝置")
	}
	return &device.Android{Client: w.android.Client, Serial: serial, Identity: v.Identity}, w.ctx, nil
}

func (a *Application) stopGuard(target *device.Android, pkg string) error {
	return a.stopGuardConsent(target, pkg, false)
}
func (a *Application) stopGuardConsent(target *device.Android, pkg string, protectedConsent bool) error {
	return a.guardStop(target, pkg, protectedConsent, false, "")
}

func (a *Application) guardStop(target *device.Android, pkg string, protectedConsent, manual bool, connection string) error {
	if a.databaseFailed() {
		return fmt.Errorf("資料庫不可用，禁止新的停止")
	}
	if a.activeGame(target.Identity.ID, target.Identity.User, pkg) {
		return fmt.Errorf("請先結束遊戲工作階段並處理商店復原")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.views[target.Serial]
	w, ok := a.workers[target.Serial]
	if manual && !ok {
		w, ok = a.browsers[target.Serial]
	}
	if !ok || w.ctx.Err() != nil || v.Identity != target.Identity || manual && (!v.Opened || w.android.Client != target.Client || a.client != target.Client || v.Connection == "" || v.Connection != connection || v.BrowseStatus == "closing" || a.closing != nil) {
		return fmt.Errorf("連線已變更，確認失效")
	}
	if slices.Contains(a.settings.Protected[scope(v.Identity)], pkg) && !protectedConsent {
		return fmt.Errorf("受保護遊戲需要額外當次確認")
	}
	for _, op := range a.pending {
		if op.Device == v.Identity.ID && op.User == v.Identity.User {
			return fmt.Errorf("請先處理這台裝置的商店復原紀錄")
		}
	}
	return nil
}

// Only an explicit manual stop may use a verified browsing connection. The
// shared stopTarget remains monitoring-only for automation and preparation.
func (a *Application) manualStopTarget(serial string) (*device.Android, context.Context, string, error) {
	t, parent, err := a.readTarget(serial)
	if err != nil {
		return nil, nil, "", err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.views[serial]
	if !v.Opened || v.Connection == "" || a.client != t.Client || a.closing != nil || v.BrowseStatus == "closing" {
		return nil, nil, "", fmt.Errorf("請先開啟並核對裝置連線")
	}
	return t, parent, v.Connection, nil
}

func (a *Application) prepareStop(c Command) error {
	a.mu.Lock()
	a.stopConfirmation = nil
	a.toolConfirmation = nil
	a.mu.Unlock()
	if !adb.Package(c.Package) || a.executor.Emergency.Load() {
		return fmt.Errorf("套件無效或已緊急停用")
	}
	prep := c.Kind == "prepare-prep-stop"
	var target *device.Android
	var parent context.Context
	var connection string
	var err error
	if prep {
		target, parent, err = a.stopTarget(c.Serial)
	} else {
		target, parent, connection, err = a.manualStopTarget(c.Serial)
	}
	if err != nil {
		return err
	}
	if err = a.guardStop(target, c.Package, true, !prep, connection); err != nil {
		return err
	}
	if prep {
		if err = a.preparationPreview(target, c.Package, ""); err != nil {
			return err
		}
	}
	ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Safety), 20*time.Second)
	defer cancel()
	p, fg, err := target.StopSafety(ctx, c.Package)
	if err != nil {
		return err
	}
	if err = a.guardStop(target, c.Package, true, !prep, connection); err != nil {
		return err
	}
	if prep {
		if fg[c.Package] {
			return fmt.Errorf("前景 App 不可作為遊戲準備停止目標")
		}
		if err = a.preparationPreview(target, c.Package, p.Install); err != nil {
			return err
		}
	}
	a.mu.Lock()
	v := a.views[c.Serial]
	confirmation := StopConfirmation{Token: playstore.NewID(), Serial: c.Serial, Device: target.Identity.ID, Session: target.Identity.Session, User: target.Identity.User, Package: c.Package, Name: a.nameChoiceLocked(v, c.Package).Text, Install: p.Install, Foreground: fg[c.Package], Expires: time.Now().Add(30 * time.Second)}
	confirmation.Protected = slices.Contains(a.settings.Protected[scope(target.Identity)], c.Package)
	confirmation.Preparation = prep
	confirmation.Client, confirmation.Connection = target.Client, connection
	a.stopConfirmation = &confirmation
	a.message = "請核對停止目標；尚未送出停止指令"
	a.mu.Unlock()
	return nil
}

func (a *Application) confirmStop(c Command) error {
	a.mu.Lock()
	confirmation := a.stopConfirmation
	a.stopConfirmation = nil // Every attempt consumes the short-lived confirmation.
	a.mu.Unlock()
	if confirmation == nil || c.Text != confirmation.Token || !c.Confirmed || time.Now().After(confirmation.Expires) {
		return fmt.Errorf("確認已失效，請重新核對")
	}
	var target *device.Android
	var parent context.Context
	var connection string
	var err error
	if confirmation.Preparation {
		target, parent, err = a.stopTarget(confirmation.Serial)
	} else {
		target, parent, connection, err = a.manualStopTarget(confirmation.Serial)
	}
	if err != nil {
		return err
	}
	if target.Identity.ID != confirmation.Device || target.Identity.Session != confirmation.Session || target.Identity.User != confirmation.User {
		return fmt.Errorf("裝置連線或使用者已變更")
	}
	if !confirmation.Preparation && (target.Client != confirmation.Client || connection != confirmation.Connection) {
		return fmt.Errorf("工具或連線已變更，請重新確認")
	}
	if confirmation.Protected && !c.AllowProtected {
		return fmt.Errorf("受保護遊戲須額外勾選當次同意")
	}
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	var before func(context.Context, int64) error
	reason := "手動當次確認；中斷及未儲存資料風險已告知"
	if confirmation.Preparation {
		reason = "遊戲準備逐一當次確認；共用自動冷卻及限次；中斷及未儲存資料風險已告知"
		before = func(ctx context.Context, exclude int64) error {
			attempts, e := a.recentAttempts(ctx, target, exclude)
			if e != nil {
				return e
			}
			return automation.Limit(attempts, automation.FromSafety(a.safetyPolicy()), confirmation.Package, time.Now())
		}
	}
	err = a.executor.Run(ctx, automation.Stop{Android: target, Package: confirmation.Package, Install: confirmation.Install, Protected: confirmation.Protected, Confirmed: true, AllowForeground: !confirmation.Preparation && confirmation.Foreground && c.AllowForeground, Reason: reason, BeforeSend: before, Guard: func(context.Context) error {
		if confirmation.Preparation {
			return a.preparationPreview(target, confirmation.Package, confirmation.Install)
		}
		return a.guardStop(target, confirmation.Package, confirmation.Protected && c.AllowProtected, true, connection)
	}})
	if err != nil {
		return err
	}
	a.mu.Lock()
	a.message = "停止指令已完成；不宣稱釋放固定 RAM，也不會自動重啟 App"
	a.mu.Unlock()
	return nil
}
