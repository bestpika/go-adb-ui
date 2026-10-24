package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

func (a *Application) rootMemory(c Command) error {
	if !c.Confirmed {
		return fmt.Errorf("root 唯讀查詢需要每次明確同意；可能出現手機 su 授權提示")
	}
	target, parent, err := a.stopTarget(c.Serial)
	if err != nil {
		return err
	}
	if !adb.Package(c.Package) {
		return fmt.Errorf("套件名稱無效")
	}
	a.mu.Lock()
	v := a.views[c.Serial]
	if err = a.checkActionTargetLocked(target, c.actionProof); err != nil {
		a.mu.Unlock()
		return err
	}
	if !v.RootAttempt.IsZero() && time.Since(v.RootAttempt) < time.Minute {
		a.mu.Unlock()
		return fmt.Errorf("root 補充每台裝置至少間隔 60 秒，失敗也計入")
	}
	v.RootAttempt = time.Now()
	a.views[c.Serial] = v
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Background), 20*time.Second)
	defer cancel()
	r := target.RootMemory(ctx, c.Package)
	a.mu.Lock()
	defer a.mu.Unlock()
	w, ok := a.workers[c.Serial]
	v = a.views[c.Serial]
	if !ok || w.ctx.Err() != nil || v.Identity != target.Identity {
		return fmt.Errorf("連線已改變，丟棄 root 結果")
	}
	v.Root = &r
	a.views[c.Serial] = v
	a.message = "root 唯讀補充完成；不寫入自動規則、不變更回收優先序，也不保證遊戲保活"
	return nil
}
