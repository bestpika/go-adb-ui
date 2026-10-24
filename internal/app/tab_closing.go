package app

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

type TabConfirmation struct {
	Offline                 bool
	Token, Serial, Endpoint string
	Target                  string
	Identity                device.Identity
	Expires                 time.Time
}

func (a *Application) prepareTabClose(serial string) error {
	endpoint := ""
	if adb.Endpoint(serial) {
		endpoint, _ = adb.CanonicalEndpoint(serial)
	} else if strings.Contains(serial, "._tcp") {
		if !adb.DisconnectService(serial) {
			return fmt.Errorf("無法核對此 mDNS 連線名稱，未中斷")
		}
		a.mu.Lock()
		v := a.views[serial]
		if v.Connection != "" && v.Identity.Session == "" {
			a.mu.Unlock()
			return fmt.Errorf("正在重新核對監測身分，請稍候再關閉標籤")
		}
		if !v.Opened || v.BrowseStatus == "closing" || a.closing != nil {
			a.mu.Unlock()
			return fmt.Errorf("此標籤未開啟或正在結束")
		}
		client := a.client
		a.tabCloseQueryID++
		queryID := a.tabCloseQueryID
		v.CloseStep, v.Error = "核對 Wi-Fi 連線端點", ""
		a.views[serial] = v
		a.wg.Add(1)
		a.mu.Unlock()
		go func() {
			defer a.wg.Done()
			ctx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
			defer cancel()
			endpoint, err := client.ResolveDisconnectEndpoint(ctx, serial)
			offline := false
			if err != nil && client.ConnectionAbsent(ctx, serial, "") == nil {
				err, offline = nil, true
			}
			if err == nil {
				err = ctx.Err()
			}
			a.mu.Lock()
			current := a.views[serial]
			if a.tabCloseQueryID == queryID && a.closing == nil && current.Opened && current.BrowseStatus != "closing" && current.Identity == v.Identity && a.stopConfirmation == nil && a.storeConfirmation == nil && a.wirelessConfirmation == nil && a.toolConfirmation == nil {
				if err != nil {
					a.message = "未關閉標籤［核對 Wi-Fi 連線端點］：" + safeError(err)
					current.Error, current.BrowseStatus = a.message, "close-failed"
					a.views[serial] = current
					slog.Error("關閉前端點核對失敗", "錯誤", safeError(err))
				} else {
					a.setTabConfirmationLocked(serial, endpoint, v.Identity)
					a.tabConfirmation.Offline = offline
				}
			}
			a.mu.Unlock()
			a.publish()
		}()
		return nil
	} else if strings.Contains(serial, ":") {
		return fmt.Errorf("無法核對此網路連線的數字 IP:埠，未中斷")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.views[serial]
	if v.Connection != "" && v.Identity.Session == "" {
		return fmt.Errorf("正在重新核對監測身分，請稍候再關閉標籤")
	}
	if !v.Opened || v.BrowseStatus == "closing" {
		return fmt.Errorf("此標籤未開啟或正在結束")
	}
	a.setTabConfirmationLocked(serial, endpoint, v.Identity)
	return nil
}

func (a *Application) setTabConfirmationLocked(serial, endpoint string, id device.Identity) {
	a.tabCloseQueryID++
	a.stopConfirmation, a.storeConfirmation, a.wirelessConfirmation, a.toolConfirmation = nil, nil, nil, nil
	a.tabConfirmation = &TabConfirmation{Token: playstore.NewID(), Serial: serial, Endpoint: endpoint, Identity: id, Expires: time.Now().Add(time.Minute)}
	if endpoint != "" {
		a.tabConfirmation.Target = endpoint
		if adb.DisconnectService(serial) {
			a.tabConfirmation.Target = serial
		}
	}
}

func (a *Application) confirmTabClose(c Command) error {
	a.mu.Lock()
	p := a.tabConfirmation
	a.tabConfirmation = nil
	if p == nil || !c.Confirmed || c.Text != p.Token || !time.Now().Before(p.Expires) || a.views[p.Serial].Identity != p.Identity || !a.views[p.Serial].Opened {
		a.mu.Unlock()
		return fmt.Errorf("關閉確認已失效，未中斷連線")
	}
	v := a.views[p.Serial]
	w := a.workers[p.Serial]
	if w.cancel != nil {
		w.cancel()
		delete(a.workers, p.Serial)
	}
	b := a.browsers[p.Serial]
	if b.cancel != nil {
		b.cancel()
	}
	delete(a.browsers, p.Serial)
	v.Selected, v.Root, v.Preparation = false, nil, nil
	v.CloseStep, v.Error = "停止此裝置背景工作", ""
	v.AutomationMode, v.BrowseStatus = "observe", "closing"
	a.views[p.Serial] = v
	target := &device.Android{Client: a.client, Serial: p.Serial, Identity: p.Identity}
	a.wg.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		ctx, cancel := context.WithTimeout(adb.WithPriority(a.ctx, adb.Safety), 30*time.Second)
		defer cancel()
		err := func() error {
			if w.done != nil {
				select {
				case <-w.done:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			if p.Identity.ID != "" {
				a.tabCloseStep(p.Serial, "核對必要商店復原")
				if err := a.restoreAuthorized(ctx, target); err != nil {
					return err
				}
				a.mu.Lock()
				pending := false
				for _, op := range a.pending {
					if op.Device == p.Identity.ID && op.User == p.Identity.User && op.RequiresRecovery() {
						pending = true
					}
				}
				a.mu.Unlock()
				if pending {
					return fmt.Errorf("商店尚待精確復原，不能關閉或中斷連線")
				}
				if a.games != nil {
					a.tabCloseStep(p.Serial, "結束遊戲紀錄")
					if err := a.games.End(ctx, p.Identity.ID, p.Identity.User, p.Identity.Session, false); err != nil {
						return err
					}
				}
			}
			if p.Offline {
				a.tabCloseStep(p.Serial, "再次核對連線已不存在")
				return target.Client.ConnectionAbsent(ctx, p.Serial, p.Endpoint)
			}
			if p.Endpoint != "" {
				a.tabCloseStep(p.Serial, "核對 Wi-Fi 端點身分")
				if p.Identity.ID != "" {
					if err := target.Verify(ctx); err != nil {
						if target.Client.ConnectionAbsent(ctx, p.Serial, p.Endpoint) == nil {
							return nil
						}
						return err
					}
				}
				a.tabCloseStep(p.Serial, "中斷指定 Wi-Fi 端點")
				if err := target.Client.Disconnect(ctx, p.Target); err != nil {
					if target.Client.ConnectionAbsent(ctx, p.Serial, p.Endpoint) == nil {
						return nil
					}
					return err
				}
			}
			return nil
		}()
		a.mu.Lock()
		v := a.views[p.Serial]
		if v.Identity == p.Identity {
			if err != nil {
				v.BrowseStatus, v.Error = "close-failed", "未關閉標籤［"+v.CloseStep+"］："+safeError(err)
				slog.Error("關閉裝置標籤失敗", "步驟", v.CloseStep, "錯誤", safeError(err))
				// Keep a minimal read-only recovery context. No sampler, automatic
				// action or old consent is resumed; restore still verifies identity.
				if p.Identity.Session != "" {
					ctx, cancel := context.WithCancel(a.ctx)
					if a.browsers == nil {
						a.browsers = map[string]worker{}
					}
					a.browsers[p.Serial] = worker{ctx: ctx, cancel: cancel, android: target}
				}
			} else {
				v.CloseStep, v.Error = "已結束", ""
				v.Opened, v.BrowseStatus = false, "closed"
				if p.Endpoint != "" {
					v.State = "disconnected"
				}
			}
			for _, op := range a.pending {
				if op.Device == p.Identity.ID && op.User == p.Identity.User {
					delete(a.storeAuthorizations, op.ID)
				}
			}
			a.views[p.Serial] = v
		}
		a.mu.Unlock()
		a.publish()
	}()
	return nil
}

func (a *Application) tabCloseStep(serial, step string) {
	a.mu.Lock()
	v := a.views[serial]
	v.CloseStep = step
	a.views[serial] = v
	a.mu.Unlock()
	a.publish()
}
