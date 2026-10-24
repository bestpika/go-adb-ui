package app

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

type StoreConfirmation struct {
	ResolveInstall                                                        bool
	InstallChange                                                         string
	Manual, Enable, EnableCheck                                           bool
	State                                                                 playstore.State
	Independent                                                           bool
	CheckEnabled                                                          bool
	PreviousOperation                                                     string
	ObservedEnabled                                                       int
	Connection                                                            string
	Token, Serial, Device, Session, Game, GameSession, Operation, Install string
	User, Original                                                        int
	Expires                                                               time.Time
}

// Independent consent follows the verified tab connection, not RAM sampling.
type storeConnection struct {
	Identity   device.Identity
	Connection string
}

func (a *Application) refreshRecovery(ctx context.Context) error {
	all, err := a.recovery.Reconcile(ctx)
	if err != nil {
		a.executor.Emergency.Store(true)
		return err
	}
	var pending []playstore.Operation
	for _, op := range all {
		if !playstore.Closed(op) {
			pending = append(pending, op)
		}
	}
	a.mu.Lock()
	a.pending = pending
	a.mu.Unlock()
	return nil
}

func (a *Application) storeDisableGuard(target *device.Android, gameID string) error {
	if a.databaseFailed() || a.executor.Emergency.Load() {
		return fmt.Errorf("急停已禁止新的商店停用")
	}
	id := target.Identity
	a.mu.Lock()
	w, ok := a.workers[target.Serial]
	if gameID == "" && !ok {
		w, ok = a.browsers[target.Serial]
	}
	v := a.views[target.Serial]
	live := ok && w.ctx.Err() == nil && v.Identity == id && v.BrowseStatus != "closing" && a.closing == nil
	if gameID == "" {
		live = live && v.Opened && v.Connection != ""
	}
	a.mu.Unlock()
	if !live {
		return fmt.Errorf("裝置工作階段已改變")
	}
	for _, g := range a.games.Snapshot() {
		if g.Device != id.ID || g.User != id.User || g.Current == nil {
			continue
		}
		s := g.Current
		if s.Connection == id.Session && s.Status == "active" {
			if _, blocked := g.Blocks[s.Package]; blocked {
				return fmt.Errorf("此遊戲曾回報領獎異常，禁止商店阻擋")
			}
			if s.ID == gameID {
				return nil
			}
		}
	}
	if gameID == "" {
		return nil
	}
	return fmt.Errorf("缺少同一連線的活躍遊戲")
}

type guardedStore struct {
	device.StoreBackend
	guard    func() error
	install  string
	original int
}

func (b guardedStore) Set(ctx context.Context, value int) error {
	if value == 3 {
		if err := b.guard(); err != nil {
			return err
		}
		s, err := b.Inspect(ctx)
		if err != nil {
			return err
		}
		if s.Install != b.install || s.Enabled != b.original || !s.Usable || !s.ForegroundKnown || s.Foreground || !s.DefaultSupported {
			return fmt.Errorf("商店派發前證據已改變")
		}
		if err = b.guard(); err != nil {
			return err
		}
	}
	return b.StoreBackend.Set(ctx, value)
}

func (a *Application) prepareStore(c Command) error {
	a.mu.Lock()
	a.storeConfirmation = nil
	a.toolConfirmation = nil
	a.stopConfirmation = nil
	a.mu.Unlock()
	target, parent, err := a.stopTarget(c.Serial)
	if c.Kind == "prepare-store-restore" || c.Kind == "prepare-store-independent" || c.Kind == "prepare-store-enable" {
		target, parent, err = a.readTarget(c.Serial)
	}
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Safety), 20*time.Second)
	defer cancel()
	if err = a.refreshRecovery(ctx); err != nil {
		return err
	}
	proof := StoreConfirmation{Token: playstore.NewID(), Serial: c.Serial, Device: target.Identity.ID, Session: target.Identity.Session, User: target.Identity.User, Expires: time.Now().Add(30 * time.Second)}
	proof.Independent = c.Kind == "prepare-store-independent"
	a.mu.Lock()
	proof.Connection = a.views[c.Serial].Connection
	pending := append([]playstore.Operation(nil), a.pending...)
	a.mu.Unlock()
	if c.Kind == "prepare-store-independent" || c.Kind == "prepare-store-enable" {
		proof, err = a.prepareManualStore(ctx, target, proof.Connection, c.Kind == "prepare-store-enable", false)
		if err != nil {
			return err
		}
		a.mu.Lock()
		if parent.Err() != nil || a.views[c.Serial].Identity != target.Identity || a.views[c.Serial].Connection != proof.Connection || a.closing != nil {
			a.mu.Unlock()
			return fmt.Errorf("裝置工作階段已改變")
		}
		a.storeConfirmation = &proof
		a.mu.Unlock()
		return nil
	}
	s, err := (device.StoreBackend{Android: target}).Inspect(ctx)
	if err != nil {
		return err
	}
	if c.Kind == "prepare-store-restore" {
		a.mu.Lock()
		for _, op := range a.pending {
			if op.ID == c.Text && op.Device == proof.Device && op.User == proof.User {
				proof.Operation = op.ID
				proof.Original = op.Original
				proof.Install = op.Install
				proof.Game = op.Game
				proof.Independent = op.Independent()
				proof.EnableCheck = op.Action == "enable"
				if op.Install != s.Install {
					proof.Manual, proof.ResolveInstall, proof.State = true, true, s
					proof.InstallChange = playstore.InstallationDifference(op, s)
				}
			}
		}
		a.mu.Unlock()
		if proof.Operation == "" {
			return fmt.Errorf("找不到目前裝置使用者的待復原操作")
		}
		proof.CheckEnabled = !proof.EnableCheck && proof.Independent && (s.Enabled == 0 || s.Enabled == 1)
		proof.ObservedEnabled = s.Enabled
		if proof.EnableCheck && !proof.ResolveInstall {
			proof.Manual, proof.Enable, proof.State = true, true, s
		}
	} else {
		for _, g := range a.games.Snapshot() {
			if !proof.Independent && g.Device == proof.Device && g.User == proof.User && g.Current != nil && g.Current.Status == "active" {
				proof.GameSession = g.Current.ID
				proof.Game = g.Current.Package
			}
		}
		if err = a.storeDisableGuard(target, proof.GameSession); err != nil {
			return err
		}
		if !proof.Independent && proof.GameSession == "" {
			return fmt.Errorf("缺少同一連線的活躍遊戲")
		}
		for _, op := range pending {
			if op.Device == proof.Device && op.User == proof.User {
				if !proof.Independent || !op.Independent() || proof.PreviousOperation != "" || op.Install != s.Install || (s.Enabled != 0 && s.Enabled != 1) {
					return fmt.Errorf("請先處理未結案復原")
				}
				proof.PreviousOperation = op.ID
			}
		}
	}
	if proof.Operation == "" {
		if !s.Installed || !s.Usable || !s.ForegroundKnown || s.Foreground || !s.DefaultSupported {
			return fmt.Errorf("商店原始狀態或能力不足，未停用")
		}
		proof.Install, proof.Original = s.Install, s.Enabled
	} else if s.Install != proof.Install && !proof.ResolveInstall {
		return fmt.Errorf("商店安裝身分已變更，請人工核對")
	}
	a.mu.Lock()
	if parent.Err() != nil || a.views[c.Serial].Identity != target.Identity || a.closing != nil || a.views[c.Serial].BrowseStatus == "closing" {
		a.mu.Unlock()
		return fmt.Errorf("裝置工作階段已改變")
	}
	a.storeConfirmation = &proof
	a.mu.Unlock()
	return nil
}

func (a *Application) confirmStore(c Command) error {
	a.mu.Lock()
	p := a.storeConfirmation
	a.storeConfirmation = nil
	a.mu.Unlock()
	if p == nil || !c.Confirmed || c.Text != p.Token || !time.Now().Before(p.Expires) {
		return fmt.Errorf("商店確認已過期或無效，未派發")
	}
	target, parent, err := a.stopTarget(p.Serial)
	if p.Operation != "" || p.Independent {
		target, parent, err = a.readTarget(p.Serial)
	}
	if err != nil {
		return err
	}
	id := target.Identity
	if id.ID != p.Device || id.User != p.User || id.Session != p.Session {
		return fmt.Errorf("確認後裝置身分已改變")
	}
	ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Safety), 30*time.Second)
	defer cancel()
	if err = a.refreshRecovery(ctx); err != nil {
		return err
	}
	if p.Manual {
		_, err = a.runManualStore(ctx, target, *p)
		refreshCtx, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer done()
		if e := a.refreshRecovery(refreshCtx); e != nil {
			return e
		}
		_ = a.refreshStore(p.Serial)
		_ = a.refreshInstalled(p.Serial)
		if err == nil && p.ResolveInstall {
			a.mu.Lock()
			a.message = "舊安裝紀錄已結案；未變更目前商店，請重新確認啟停"
			a.mu.Unlock()
		}
		return err
	}
	b := guardedStore{StoreBackend: device.StoreBackend{Android: target}, install: p.Install, original: p.Original, guard: func() error {
		a.mu.Lock()
		connection := a.views[p.Serial].Connection
		a.mu.Unlock()
		if p.Independent && (p.Connection == "" || connection != p.Connection) {
			return fmt.Errorf("商店確認的連線已改變")
		}
		return a.storeDisableGuard(target, p.GameSession)
	}}
	if p.Operation == "" {
		if err = b.guard(); err != nil {
			return err
		}
		if p.PreviousOperation != "" {
			a.mu.Lock()
			pending := append([]playstore.Operation(nil), a.pending...)
			a.mu.Unlock()
			found := false
			for _, op := range pending {
				if op.ID == p.PreviousOperation && op.Device == p.Device && op.User == p.User && op.Install == p.Install && op.Independent() {
					found = true
					_, err = a.recovery.CheckIndependentEnabled(ctx, b, op, p.Original, true)
					break
				}
			}
			if !found {
				return fmt.Errorf("原商店停用紀錄已改變，請重新確認")
			}
			if err != nil {
				return fmt.Errorf("尚未核對手機啟用並結案，未再次停用：%w", err)
			}
		}
		var op playstore.Operation
		if p.Independent {
			op, err = a.recovery.DisableIndependent(ctx, b, true)
		} else {
			op, err = a.recovery.Disable(ctx, b, p.Game, true)
		}
		if op.ID != "" && !playstore.Closed(op) {
			a.mu.Lock()
			a.storeAuthorizations[op.ID] = true
			if p.Independent {
				if a.storeConnections == nil {
					a.storeConnections = map[string]storeConnection{}
				}
				a.storeConnections[op.ID] = storeConnection{Identity: id, Connection: p.Connection}
			}
			a.mu.Unlock()
		}
	} else {
		a.mu.Lock()
		pending := append([]playstore.Operation(nil), a.pending...)
		a.mu.Unlock()
		found := false
		for _, op := range pending {
			if op.ID == p.Operation && op.Install == p.Install && op.Original == p.Original {
				found = true
				if p.EnableCheck {
					_, err = a.recovery.CheckEnable(ctx, b, op, true)
				} else if p.CheckEnabled {
					a.mu.Lock()
					connection := a.views[p.Serial].Connection
					a.mu.Unlock()
					if connection == "" || connection != p.Connection {
						return fmt.Errorf("商店核對的連線已改變")
					}
					_, err = a.recovery.CheckIndependentEnabled(ctx, b, op, p.ObservedEnabled, true)
				} else {
					_, err = a.recovery.Restore(ctx, b, op, true)
				}
				break
			}
		}
		if !found {
			return fmt.Errorf("復原紀錄已改變，請重新核對")
		}
	}
	refreshCtx, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer done()
	if e := a.refreshRecovery(refreshCtx); e != nil {
		return e
	}
	_ = a.refreshStore(p.Serial)
	_ = a.refreshInstalled(p.Serial)
	if err != nil {
		return fmt.Errorf("商店操作未確認完成，請保留復原紀錄：%w", err)
	}
	a.mu.Lock()
	a.message = "商店狀態已核對；不保證阻擋所有跳轉或正常領獎"
	a.mu.Unlock()
	return nil
}

// Normal session completion reuses only this process's same-connection consent.
func (a *Application) restoreAuthorized(ctx context.Context, target *device.Android) error {
	return a.restoreStoreScope(ctx, target, false)
}

func (a *Application) restoreStoreScope(ctx context.Context, target *device.Android, gameOnly bool) error {
	if err := a.refreshRecovery(ctx); err != nil {
		return err
	}
	a.mu.Lock()
	var operations []playstore.Operation
	for _, op := range a.pending {
		if !op.GameLinked() {
			continue
		}
		sameConnection := op.Session == target.Identity.Session
		if (!gameOnly || !op.Independent()) && op.Device == target.Identity.ID && op.User == target.Identity.User && sameConnection && a.storeAuthorizations[op.ID] {
			operations = append(operations, op)
		}
	}
	a.mu.Unlock()
	for _, op := range operations {
		if _, err := a.recovery.Restore(ctx, device.StoreBackend{Android: target}, op, true); err != nil {
			return err
		}
	}
	return a.refreshRecovery(ctx)
}

func (a *Application) refreshStore(serial string) error {
	target, parent, err := a.readTarget(serial)
	if err != nil {
		return err
	}
	a.mu.Lock()
	v := a.views[serial]
	if v.StoreLoading || parent.Err() != nil || v.Identity != target.Identity || v.BrowseStatus == "closing" || a.closing != nil {
		a.mu.Unlock()
		return fmt.Errorf("商店狀態正在核對，或裝置連線已改變")
	}
	v.StoreLoading = true
	connection := v.Connection
	a.views[serial] = v
	a.wg.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Background), 20*time.Second)
		defer cancel()
		s, err := (device.StoreBackend{Android: target}).Inspect(ctx)
		a.mu.Lock()
		v := a.views[serial]
		if v.Identity == target.Identity && v.Connection == connection && a.client == target.Client {
			v.StoreLoading = false
			a.views[serial] = v
		}
		if parent.Err() == nil && v.Identity == target.Identity && v.Connection == connection && a.client == target.Client && v.BrowseStatus != "closing" && a.closing == nil {
			v.StoreError = ""
			if err != nil {
				v.StoreError = "商店狀態核對失敗：" + safeError(err)
			} else {
				v.Store, v.StoreAt = &s, time.Now()
			}
			a.views[serial] = v
		}
		a.mu.Unlock()
		a.publish()
	}()
	return nil
}

func (a *Application) exportRecovery(id string) error {
	a.mu.Lock()
	pending := append([]playstore.Operation(nil), a.pending...)
	a.mu.Unlock()
	for _, op := range pending {
		if op.ID != id {
			continue
		}
		path := filepath.Join(a.directory, "recovery", op.ID+".txt")
		if err := config.AtomicWrite(path, []byte(playstore.Summary(op))); err != nil {
			return err
		}
		a.mu.Lock()
		a.message = "已匯出復原摘要：" + path
		a.mu.Unlock()
		return nil
	}
	return fmt.Errorf("找不到待復原紀錄")
}
