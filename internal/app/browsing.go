package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

func (a *Application) readTarget(serial string) (*device.Android, context.Context, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	w, ok := a.workers[serial]
	if !ok {
		w, ok = a.browsers[serial]
	}
	v := a.views[serial]
	if !ok || w.ctx.Err() != nil || v.Identity.Session == "" {
		return nil, nil, fmt.Errorf("請重新開啟裝置並核對身分")
	}
	return &device.Android{Client: w.android.Client, Serial: serial, Identity: v.Identity}, w.ctx, nil
}

// Browsing establishes identity without starting any sampling or side effects.
func (a *Application) openDevice(serial string) error {
	a.mu.Lock()
	v, ok := a.views[serial]
	if !ok || v.State != "device" {
		a.mu.Unlock()
		return fmt.Errorf("裝置尚未就緒或未授權，請重新偵測")
	}
	if v.Opened && v.BrowseStatus != "failed" && v.BrowseStatus != "closed" && v.BrowseStatus != "close-failed" {
		a.mu.Unlock()
		return nil
	}
	if a.browsers == nil {
		a.browsers = map[string]worker{}
	}
	ctx, cancel := context.WithCancel(a.ctx)
	target := &device.Android{Client: a.client, Serial: serial}
	w := worker{ctx: ctx, cancel: cancel, android: target}
	a.browsers[serial] = w
	v.Opened, v.BrowseStatus, v.Error, v.AliasOf = true, "connecting", "", ""
	a.views[serial] = v
	a.wg.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		probe, stop := context.WithTimeout(ctx, 30*time.Second)
		defer stop()
		id, err := target.ReadIdentity(probe)
		if err == nil {
			err = target.Client.BindPhysical(serial, id.ID+"/"+id.Boot)
		}
		a.mu.Lock()
		if a.browsers[serial].android != target || ctx.Err() != nil {
			a.mu.Unlock()
			return
		}
		v := a.views[serial]
		if err == nil {
			for otherSerial, other := range a.views {
				if otherSerial == serial || !other.Opened || other.Identity.ID != id.ID {
					continue
				}
				if other.Identity.Boot != id.Boot || other.Identity.User != id.User {
					a.resumeBlocked = true
					for key, active := range a.workers {
						if a.views[key].Identity.ID == id.ID {
							active.cancel()
							delete(a.workers, key)
							conflict := a.views[key]
							conflict.Selected, conflict.Root, conflict.Preparation = false, nil, nil
							conflict.AutomationMode = "observe"
							conflict.Error = "裝置身分證據衝突，已撤權；請重新核對手機"
							a.views[key] = conflict
						}
					}
					a.invalidateBrowsersLocked("裝置身分證據衝突，請重新核對手機")
					a.stopConfirmation, a.storeConfirmation, a.wirelessConfirmation = nil, nil, nil
					a.storeAuthorizations = map[string]bool{}
					a.executor.Emergency.Store(true)
					err = fmt.Errorf("裝置身分證據衝突，不合併標籤")
					break
				}
				v.AliasOf, v.Opened = otherSerial, false
				cancel()
				delete(a.browsers, serial)
				break
			}
		}
		if err != nil {
			v.BrowseStatus, v.Error = "failed", err.Error()
		} else {
			id.Session = playstore.NewID()
			if v.Identity.ID != id.ID || v.Identity.User != id.User {
				v.Installed, v.SystemPackages, v.Names = nil, nil, nil
				v.DisabledPackages = nil
				v.InstalledAt, v.InstalledError = time.Time{}, ""
			}
			target.Identity = id
			v.Identity, v.BrowseStatus = id, "ready"
			v.Connection = id.Session
			v.Store, v.StoreAt, v.StoreError = nil, time.Time{}, ""
			v.StoreLoading = false
			if v.Names == nil {
				v.Names = map[string]appname.Name{}
			}
		}
		a.views[serial] = v
		a.mu.Unlock()
		a.publish()
		if err == nil && v.Opened {
			_ = a.refreshInstalled(serial)
		}
	}()
	return nil
}

func (a *Application) invalidateBrowsersLocked(reason string) {
	if a.serviceConnectCancel != nil {
		a.serviceConnectCancel()
	}
	if a.discoveryCancel != nil {
		a.discoveryCancel()
	}
	a.discovery = Discovery{Status: "stale", Detail: "連線狀態已變更，請重新探索"}
	a.tabCloseQueryID++
	a.tabConfirmation = nil
	for serial, w := range a.browsers {
		w.cancel()
		delete(a.browsers, serial)
		v := a.views[serial]
		v.Connection = ""
		v.StoreLoading = false
		v.BrowseStatus, v.Error = "failed", reason
		a.views[serial] = v
	}
}

func (a *Application) refreshInstalled(serial string) error {
	a.mu.Lock()
	v := a.views[serial]
	w, ok := a.browsers[serial]
	if monitoring, active := a.workers[serial]; active {
		w, ok = monitoring, true
	}
	if !ok || !v.Opened || w.ctx.Err() != nil || v.Identity.Session == "" {
		a.mu.Unlock()
		return fmt.Errorf("請先開啟並核對裝置標籤")
	}
	if v.BrowseStatus == "loading" || v.BrowseStatus == "closing" {
		a.mu.Unlock()
		return fmt.Errorf("裝置工作進行中")
	}
	android := &device.Android{Client: w.android.Client, Serial: serial, Identity: v.Identity}
	v.BrowseStatus, v.InstalledError = "loading", ""
	ctx, cancel := context.WithTimeout(adb.WithPriority(w.ctx, adb.Background), 30*time.Second)
	if a.catalogCancels == nil {
		a.catalogCancels = map[string]context.CancelFunc{}
	}
	a.catalogCancels[serial] = cancel
	a.views[serial] = v
	a.wg.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		defer cancel()
		items, systems, err := android.InstalledCatalog(ctx)
		var disabled map[string]bool
		var stateErr error
		if err == nil {
			disabled, stateErr = android.DisabledPackages(ctx, items)
		}
		a.mu.Lock()
		v := a.views[serial]
		current := a.browsers[serial].android == w.android || a.workers[serial].android == w.android
		if current && w.ctx.Err() == nil && v.Identity == android.Identity && v.BrowseStatus == "loading" {
			delete(a.catalogCancels, serial)
			v.BrowseStatus = "ready"
			if err != nil {
				v.InstalledError = "清單讀取失敗，保留舊資料：" + err.Error()
			} else {
				v.Installed, v.SystemPackages, v.InstalledAt = items, systems, time.Now()
				v.DisabledPackages, v.ControlStateError = disabled, ""
				if stateErr != nil {
					v.ControlStateError = "停用狀態未核對：" + stateErr.Error()
				}
			}
			a.views[serial] = v
		}
		a.mu.Unlock()
		if current && w.ctx.Err() == nil && v.Identity == android.Identity && err == nil {
			a.observeNames(ctx, items, "", nil, "", "")
		}
		a.publish()
	}()
	return nil
}
