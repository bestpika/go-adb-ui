package app

import (
	"encoding/json"
	"fmt"

	"github.com/bestpika/go-adb-ui/internal/config"
)

func (a *Application) changeSettings(c Command) error {
	if !c.Confirmed {
		return fmt.Errorf("調整設定須明確同意撤銷授權及重新監測")
	}
	var tuning config.Tuning
	if len(c.Text) > 4096 {
		return fmt.Errorf("設定內容過大")
	}
	if err := json.Unmarshal([]byte(c.Text), &tuning); err != nil {
		return fmt.Errorf("設定內容無效：%w", err)
	}
	// Do not interrupt an active game or strand a normal-end recovery authorization.
	for _, state := range a.games.Snapshot() {
		if state.Current != nil && state.Current.Status == "active" {
			return fmt.Errorf("請先結束遊戲工作階段，再調整設定")
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.pending) != 0 || a.closing != nil {
		return fmt.Errorf("請先處理商店復原或關閉流程")
	}
	next, err := a.settings.WithTuning(tuning)
	if err != nil {
		return err
	}
	// Persist before changing memory. A failed write leaves all current settings intact.
	if err = a.saveSettingsLocked(next); err != nil {
		return err
	}
	for serial, w := range a.workers {
		w.cancel()
		delete(a.workers, serial)
		v := a.views[serial]
		v.Selected, v.Root, v.Preparation = false, nil, nil
		v.AutomationMode, v.AutomationReason = "observe", "設定已變更，請重新選取監測"
		v.Error = "舊連線已停止，最後數值不作自動決策"
		a.views[serial] = v
	}
	a.stopConfirmation, a.storeConfirmation, a.wirelessConfirmation = nil, nil, nil
	a.storeAuthorizations = map[string]bool{}
	a.settings = next
	a.resumeBlocked = true
	a.message = "設定已保存；所有連線與副作用授權已撤銷，請重新選取監測。歷史容量為清理目標，不刪必要稽核與復原證據"
	return nil
}

func (a *Application) safetyPolicy() config.Safety {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings.Safety
}
