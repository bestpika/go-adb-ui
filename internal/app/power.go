package app

// PowerEvent deliberately invalidates the connection rather than trying to
// restore a phone while Windows may be suspending. No device command is sent.
func (a *Application) PowerEvent(kind uint32) {
	if kind != 4 && kind != 7 && kind != 18 {
		return
	}
	a.mu.Lock()
	a.resumeBlocked = true
	a.invalidateBrowsersLocked("睡眠／喚醒後請重新開啟裝置連線")
	a.stopConfirmation, a.storeConfirmation = nil, nil
	a.wirelessConfirmation = nil
	a.storeAuthorizations = make(map[string]bool)
	for serial, w := range a.workers {
		w.cancel()
		delete(a.workers, serial)
		v := a.views[serial]
		v.Selected = false
		v.Root = nil
		v.AutomationMode = "observe"
		v.AutomationReason = "Windows 電源狀態改變，連線授權已撤銷"
		v.Error = "睡眠／喚醒後須重新選取監測並核對身分；保留的數值已過期"
		a.views[serial] = v
	}
	a.message = "Windows 睡眠／喚醒：監測已暫停，短效確認與自動復原授權已撤銷；待復原紀錄保留，請重新連線後逐筆確認"
	a.mu.Unlock()
	a.publish()
}
