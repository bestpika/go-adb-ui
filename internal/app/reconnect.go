package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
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

// Only observe transports already exposed by ADB; never connect/pair or scan.
func (a *Application) resumeSelected() {
	a.mu.Lock()
	if a.smoke || a.resumeBlocked || a.closing != nil || len(a.settings.Devices) == 0 || a.client.Path == "" {
		a.mu.Unlock()
		return
	}
	wanted, client := slices.Clone(a.settings.Devices), a.client
	a.mu.Unlock()
	ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
	defer cancel()
	devices, err := client.Devices(ctx)
	if err != nil {
		return
	}
	for index, transport := range devices {
		if index >= 32 || ctx.Err() != nil {
			break
		}
		a.mu.Lock()
		if a.resumeBlocked || a.closing != nil || client != a.client {
			a.mu.Unlock()
			return
		}
		v := a.views[transport.Serial]
		v.Serial, v.Model, v.State = transport.Serial, transport.Model, transport.State
		a.views[transport.Serial] = v
		_, running := a.workers[transport.Serial]
		full := len(a.workers) >= 4
		a.mu.Unlock()
		if running || full || transport.State != "device" {
			continue
		}
		probe := &device.Android{Client: client, Serial: transport.Serial}
		id, err := probe.ReadIdentity(ctx)
		if err != nil || !slices.Contains(wanted, scope(id)) {
			continue
		}
		a.mu.Lock()
		duplicate := false
		for serial, other := range a.views {
			if other.Selected && other.Identity.ID == id.ID && a.workers[serial].ctx != nil {
				duplicate = true
			}
		}
		a.mu.Unlock()
		if !duplicate {
			_ = a.startMonitoring(transport.Serial, scope(id))
		}
	}
	a.publish()
}
