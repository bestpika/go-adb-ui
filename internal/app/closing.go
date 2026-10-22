package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
)

type ClosingState struct {
	Phase, Message string
	Deadline       time.Time
}

// RequestClose cancels ordinary work, but keeps the client and durable recovery
// service alive. One absolute deadline covers all devices, including queueing.
func (a *Application) RequestClose() {
	a.executor.Emergency.Store(true)
	a.mu.Lock()
	if a.maintenanceCancel != nil {
		a.maintenanceCancel()
	}
	if a.closing != nil {
		a.mu.Unlock()
		return
	}
	a.closing = &ClosingState{Phase: "restoring", Message: "正在核對本次已授權的商店復原，全部裝置合計最多 30 秒", Deadline: time.Now().Add(30 * time.Second)}
	a.stopConfirmation, a.storeConfirmation = nil, nil
	a.wirelessConfirmation = nil
	a.closeTargets = nil
	for serial, w := range a.workers {
		v := a.views[serial]
		if v.Identity.Session != "" {
			a.closeTargets = append(a.closeTargets, &device.Android{Client: w.android.Client, Serial: serial, Identity: v.Identity})
		}
		w.cancel()
	}
	a.mu.Unlock()
	select {
	case a.closeRequests <- struct{}{}:
	default:
	}
	a.publish()
}

func (a *Application) finishClose() {
	a.finishCloseWith(a.restoreAuthorized, a.refreshRecovery)
}

func (a *Application) finishCloseWith(restore func(context.Context, *device.Android) error, refresh func(context.Context) error) {
	a.mu.Lock()
	if a.closing == nil || a.closing.Phase != "restoring" {
		a.mu.Unlock()
		return
	}
	deadline := a.closing.Deadline
	targets := append([]*device.Android(nil), a.closeTargets...)
	a.mu.Unlock()
	ctx, cancel := context.WithDeadline(adb.WithPriority(a.ctx, adb.Safety), deadline)
	defer cancel()
	var failure error
	for _, target := range targets {
		if err := restore(ctx, target); err != nil {
			failure = err
		}
	}
	if err := refresh(ctx); err != nil {
		failure = err
	}
	a.mu.Lock()
	defer a.publishAfterUnlock()
	if failure != nil || len(a.pending) != 0 {
		a.closing.Phase = "blocked"
		a.closing.Message = "商店復原尚未全部確認。可返回程式重新連線處理；仍要離開會保留所有復原紀錄，不保證手機商店已恢復。"
		if failure != nil {
			a.closing.Message += " " + failure.Error()
		}
		return
	}
	a.closing.Phase = "ready"
	a.closing.Message = "已核對無待復原紀錄，可以離開"
}

func (a *Application) publishAfterUnlock() {
	a.mu.Unlock()
	a.publish()
}

func (a *Application) closeChoice(kind string, confirmed bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closing == nil || a.closing.Phase != "blocked" {
		return fmt.Errorf("目前沒有需要選擇的關閉確認")
	}
	if kind == "exit-return" {
		a.closing = nil
		a.closeTargets = nil
		a.message = "已返回程式；監測已暫停，新的停止／商店停用仍為緊急停用，復原可用"
		return nil
	}
	if !confirmed {
		return fmt.Errorf("離開前必須明確確認未結案風險")
	}
	a.closing.Phase = "ready"
	a.closing.Message = "依當次選擇離開，未結復原紀錄仍保留"
	return nil
}
