package app

import (
	"context"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/appcontrol"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"slices"
	"time"
)

func (a *Application) featureTarget(serial string) (*device.Android, string, error) {
	target, _, e := a.readTarget(serial)
	if e != nil {
		return nil, "", e
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.views[serial]
	if v.Connection == "" || !v.Opened || a.closing != nil {
		return nil, "", fmt.Errorf("請先開啟並核對裝置標籤")
	}
	return target, v.Connection, nil
}
func (a *Application) controlGuard(p *featureProof, pkg string) error {
	if a.db == nil || a.databaseFailed() {
		return fmt.Errorf("資料故障，拒絕 App 狀態變更")
	}
	if !p.Restore && a.executor.Emergency.Load() {
		return fmt.Errorf("緊急停用，拒絕新的 App 停用")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.views[p.Identity.Serial]
	if a.closing != nil || v.Connection != p.Connection || a.client != p.Client || !sameConnection(v.Identity, p.Identity) || v.BrowseStatus == "closing" {
		return fmt.Errorf("App 停用目標連線已變更")
	}
	if p.Restore {
		return nil
	}
	for _, g := range a.games.Snapshot() {
		if g.Device == p.Identity.ID && g.User == p.Identity.User && g.Current != nil && g.Current.Status == "active" && g.Current.Package == pkg {
			return fmt.Errorf("活動遊戲不可停用")
		}
	}
	if slices.Contains(a.settings.Protected[scope(v.Identity)], pkg) {
		return fmt.Errorf("受保護 App 不可停用")
	}
	for _, op := range a.pending {
		if op.Device == p.Identity.ID && op.User == p.Identity.User && op.RequiresRecovery() {
			return fmt.Errorf("請先處理商店待復原責任")
		}
	}
	return nil
}
func (a *Application) prepareAppControl(c Command) error {
	if len(c.Packages) == 0 || len(c.Packages) > 128 {
		return fmt.Errorf("請選取 1 至 128 個一般 App 或 Google Play 商店")
	}
	pkgs := slices.Clone(c.Packages)
	slices.Sort(pkgs)
	pkgs = slices.Compact(pkgs)
	for _, pkg := range pkgs {
		if !adb.Package(pkg) {
			return fmt.Errorf("App 套件名稱無效")
		}
	}
	t, connection, e := a.featureTarget(c.Serial)
	if e != nil {
		return e
	}
	p := a.beginFeature("app-control")
	p.Identity = t.Identity
	p.Connection = connection
	p.Client = t.Client
	p.Packages = pkgs
	p.Restore = c.Kind == "prepare-app-restore"
	p.Enable = c.Kind == "prepare-app-enable"
	p.States = map[string]appcontrol.State{}
	p.Operations = map[string]string{}
	p.EnableChecks = map[string]bool{}
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		ctx, cancel := context.WithTimeout(adb.WithPriority(a.ctx, adb.Safety), 30*time.Second)
		defer cancel()
		ops, e := a.features.service.Reconcile(ctx)
		if e == nil {
			for _, pkg := range pkgs {
				if pkg == playstore.Package {
					proof, err := a.prepareManualStore(ctx, t, connection, p.Enable, p.Restore)
					if err != nil {
						e = err
						break
					}
					if proof.ResolveInstall {
						e = fmt.Errorf("商店安裝資訊已變更，請先到商店頁核對並結束舊紀錄，再重新執行批次")
						break
					}
					p.Store = &proof
					p.States[pkg] = appcontrol.State{Enabled: proof.State.Enabled}
					p.Operations[pkg] = proof.Operation
					p.EnableChecks[pkg] = proof.EnableCheck
					continue
				}
				b := device.AppControlBackend{Android: t, Guard: func() error { return a.controlGuard(p, pkg) }}
				st, err := b.Inspect(ctx, pkg)
				if err != nil {
					e = fmt.Errorf("%s：%w", pkg, err)
					break
				}
				p.States[pkg] = st
				if p.Restore || p.Enable {
					for _, o := range ops {
						if o.Device == t.Identity.ID && o.User == t.Identity.User && o.Package == pkg && !o.Closed() {
							if o.Action == "" || p.Enable && o.Action == "enable" {
								p.Operations[pkg] = o.ID
								p.EnableChecks[pkg] = o.Action == "enable"
							}
						}
					}
					if p.Restore && p.Operations[pkg] == "" {
						e = fmt.Errorf("%s 沒有可信的本工具停用原值，不能擅自啟用", pkg)
						break
					}
				}
			}
		}
		p.Title = "批次停用 App"
		if p.Restore {
			p.Title = "依原始狀態批次還原 App"
		}
		if p.Enable {
			p.Title = "批次啟用 App"
		}
		p.Lines = []string{"裝置：" + t.Identity.ID + fmt.Sprintf(" · Android 使用者 %d", t.Identity.User), "不解除安裝或清資料。一般 App 持續停用，關閉程式或重開手機不自動還原；可能影響通知、排程及 App 連動。", "逐項執行，不是全有全無交易；遇未知、斷線或身分變更暫停剩餘項，不自動重送或回滾。"}
		if p.Store != nil {
			p.Lines = append(p.Lines, "Google Play 商店使用獨立商店復原紀錄，與商店頁共用原值。停用影響所有 App 的更新、內購、授權與領獎；不保證阻擋跳轉或保活。不動 Play 服務，手動停用不因關閉程式或遊戲而啟用。")
			if p.Store.CheckEnabled || p.Store.PreviousOperation != "" {
				p.Lines = append(p.Lines, "商店已外部啟用：先兩次唯讀核對舊紀錄並結案，保留外部值；重新停用另建目前原值證據。")
			}
		}
		for _, pkg := range pkgs {
			action := "停用"
			if p.EnableChecks[pkg] {
				action = "僅核對上次啟用結果，不重送；未變更則結案，需再次操作才啟用"
			} else if p.Restore || p.Operations[pkg] != "" {
				action = "恢復本工具停用前原值"
			} else if p.Enable {
				action = "明確設為啟用，不宣稱恢復原值"
			}
			p.Lines = append(p.Lines, fmt.Sprintf("%s · 核對狀態 %d · %s", pkg, p.States[pkg].Enabled, action))
		}
		if e == nil {
			e = a.showFeature(p)
		}
		if e != nil {
			a.messageError(e)
		}
		a.publish()
	}()
	return nil
}
func (a *Application) runAppControl(p *featureProof) error {
	a.mu.Lock()
	if a.features.BatchRunning || a.closing != nil {
		a.mu.Unlock()
		return fmt.Errorf("停用批次仍在處理或程式正在關閉")
	}
	ctx, cancel := context.WithTimeout(adb.WithPriority(a.ctx, adb.Safety), time.Duration(len(p.Packages))*30*time.Second)
	a.features.controlCancel = cancel
	a.features.controlProof = p
	a.features.BatchRunning = true
	a.features.BatchSerial = p.Identity.Serial
	a.features.Batch = nil
	a.mu.Unlock()
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		defer cancel()
		defer func() {
			a.mu.Lock()
			a.features.BatchRunning = false
			a.features.controlCancel = nil
			a.features.controlProof = nil
			a.mu.Unlock()
			a.publish()
		}()
		t := &device.Android{Client: p.Client, Serial: p.Identity.Serial, Identity: p.Identity}
		var results []BatchResult
		halt := false
		for _, pkg := range p.Packages {
			row := BatchResult{Package: pkg}
			if halt {
				row.Status = "skipped"
				row.Detail = "前項未確認，未派發"
				results = append(results, row)
				continue
			}
			one, done := context.WithTimeout(ctx, 30*time.Second)
			var op appcontrol.Operation
			var e error
			noop := false
			if pkg == playstore.Package {
				var storeOp playstore.Operation
				if p.Store == nil {
					e = fmt.Errorf("缺少商店確認證據")
				} else {
					storeOp, e = a.runManualStore(one, t, *p.Store)
					noop = storeOp.ID == "" && e == nil
				}
				op.Status = storeOp.Status
				refresh, cancel := context.WithTimeout(context.WithoutCancel(one), 5*time.Second)
				if err := a.refreshRecovery(refresh); e == nil {
					e = err
				}
				cancel()
			} else {
				b := device.AppControlBackend{Android: t, Guard: func() error { return a.controlGuard(p, pkg) }}
				var st appcontrol.State
				st, e = b.Inspect(one, pkg)
				if e == nil && st != p.States[pkg] {
					e = fmt.Errorf("確認後 App 狀態或安裝已變更")
				}
				noop = e == nil && (p.Enable && p.Operations[pkg] == "" && (st.Enabled == 0 || st.Enabled == 1) || !p.Enable && !p.Restore && st.Enabled >= 2)
				if e == nil && !noop {
					if p.EnableChecks[pkg] {
						op, e = a.features.service.CheckEnable(one, b, p.Operations[pkg], true)
					} else if p.Restore || p.Operations[pkg] != "" {
						op, e = a.features.service.Restore(one, b, p.Operations[pkg], true)
					} else if p.Enable {
						op, e = a.features.service.Enable(one, b, pkg, true)
					} else {
						op, e = a.features.service.Disable(one, b, pkg, true)
					}
				}
			}
			done()
			row.Status = "success"
			row.Detail = "狀態已讀回確認"
			if noop {
				row.Status, row.Detail = "skipped", "已符合目標狀態，未派發變更"
			}
			if op.Status == "aborted" && e == nil {
				row.Status, row.Detail = "skipped", "上次啟用未生效，僅核對結案；尚未重送，請重新確認才啟用"
			}
			if e != nil {
				row.Status = "failed"
				row.Detail = safeError(e)
				if op.Status == "unknown" || op.Status == "restoring" {
					row.Status = "unknown"
				}
				halt = true
			}
			results = append(results, row)
			a.mu.Lock()
			a.features.Batch = slices.Clone(results)
			a.mu.Unlock()
			a.publish()
		}
		refresh, c := context.WithTimeout(a.ctx, 5*time.Second)
		ops, e := a.features.service.Reconcile(refresh)
		c()
		a.mu.Lock()
		a.features.Batch = results
		if e == nil {
			a.features.Controls = ops
		}
		a.mu.Unlock()
		_ = a.refreshInstalled(p.Identity.Serial)
		if p.Store != nil {
			_ = a.refreshStore(p.Identity.Serial)
		}
		a.publish()
	}()
	return nil
}
