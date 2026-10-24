package app

import (
	"fmt"
	"slices"
)

// Caller holds a.mu. Store only verified device/user scopes, never endpoints.
func (a *Application) rememberLocked(key string, selected bool) error {
	next := a.settings
	next.Devices = slices.Clone(next.Devices)
	i := slices.Index(next.Devices, key)
	if selected {
		if i >= 0 {
			return nil
		}
		if len(next.Devices) >= 4 {
			return fmt.Errorf("已記憶四台裝置，請先移除不需要的記憶選擇")
		}
		next.Devices = append(next.Devices, key)
	} else {
		if i < 0 {
			return nil
		}
		next.Devices = slices.Delete(next.Devices, i, i+1)
	}
	if err := a.saveSettingsLocked(next); err != nil {
		return err
	}
	a.settings = next
	return nil
}

func (a *Application) forgetMonitor(key string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.rememberLocked(key, false); err != nil {
		return err
	}
	for serial, w := range a.workers {
		if scope(a.views[serial].Identity) == key {
			w.cancel()
			delete(a.workers, serial)
			v := a.views[serial]
			v.Selected, v.Root = false, nil
			v.AutomationMode = "observe"
			a.views[serial] = v
		}
	}
	a.message = "已移除記憶選擇並停止該手機監測；保護設定與待復原紀錄仍保留"
	return nil
}

// Legacy remembered scopes remain removable, but never reopen tabs, probe
// transports or restart monitoring. All new monitoring is an explicit command.
func (a *Application) resumeSelected() {
}
