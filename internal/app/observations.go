package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func (a *Application) flushObservations(ctx context.Context, target *device.Android, rt *autoRuntime, force bool) {
	if rt == nil || a.databaseFailed() {
		return
	}
	rt.mu.Lock()
	summary := rt.observations.Take(time.Now(), force)
	rt.mu.Unlock()
	if summary == nil {
		return
	}
	data, err := json.Marshal(summary)
	if err == nil {
		_, err = a.db.Audit(ctx, store.Event{At: time.Now(), Device: target.Identity.ID, User: target.Identity.User, Session: target.Identity.Session, Kind: "rule-observation", Result: "summary", Detail: "規則觀察彙整；次數不是停止次數，不證明副作用已執行。未滿一分鐘可能尚未保存，異常結束可能遺失；Overflow 為超過 128 種原因的觀察數。\n" + string(data)})
	}
	if err != nil {
		if errors.Is(err, store.ErrQueueFull) {
			a.Emergency()
		} else {
			a.databaseFault(err)
		}
		a.messageError(fmt.Errorf("規則觀察彙整未保存；不會當作停止稽核成功：%w", err))
	}
}
