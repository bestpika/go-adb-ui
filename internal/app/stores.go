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
	Token, Serial, Device, Session, Game, GameSession, Operation, Install string
	User, Original                                                        int
	Expires                                                               time.Time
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
	v := a.views[target.Serial]
	live := ok && w.ctx.Err() == nil && v.Identity == id
	a.mu.Unlock()
	if !live {
		return fmt.Errorf("裝置工作階段已改變")
	}
	for _, g := range a.games.Snapshot() {
		if g.Device != id.ID || g.User != id.User || g.Current == nil {
			continue
		}
		s := g.Current
		if s.ID == gameID && s.Connection == id.Session && s.Status == "active" {
			if _, blocked := g.Blocks[s.Package]; blocked {
				return fmt.Errorf("此遊戲曾回報領獎異常，禁止商店阻擋")
			}
			return nil
		}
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
	a.stopConfirmation = nil
	a.mu.Unlock()
	target, parent, err := a.stopTarget(c.Serial)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Safety), 20*time.Second)
	defer cancel()
	if err = a.refreshRecovery(ctx); err != nil {
		return err
	}
	proof := StoreConfirmation{Token: playstore.NewID(), Serial: c.Serial, Device: target.Identity.ID, Session: target.Identity.Session, User: target.Identity.User, Expires: time.Now().Add(30 * time.Second)}
	if c.Kind == "prepare-store-restore" {
		a.mu.Lock()
		for _, op := range a.pending {
			if op.ID == c.Text && op.Device == proof.Device && op.User == proof.User {
				proof.Operation = op.ID
				proof.Original = op.Original
				proof.Install = op.Install
				proof.Game = op.Game
			}
		}
		a.mu.Unlock()
		if proof.Operation == "" {
			return fmt.Errorf("找不到目前裝置使用者的待復原操作")
		}
	} else {
		for _, g := range a.games.Snapshot() {
			if g.Device == proof.Device && g.User == proof.User && g.Current != nil && g.Current.Status == "active" {
				proof.GameSession = g.Current.ID
				proof.Game = g.Current.Package
			}
		}
		if err = a.storeDisableGuard(target, proof.GameSession); err != nil {
			return err
		}
		a.mu.Lock()
		for _, op := range a.pending {
			if op.Device == proof.Device && op.User == proof.User {
				a.mu.Unlock()
				return fmt.Errorf("請先處理未結案復原")
			}
		}
		a.mu.Unlock()
	}
	s, err := (device.StoreBackend{Android: target}).Inspect(ctx)
	if err != nil {
		return err
	}
	if proof.Operation == "" {
		if !s.Installed || !s.Usable || !s.ForegroundKnown || s.Foreground || !s.DefaultSupported {
			return fmt.Errorf("商店原始狀態或能力不足，未停用")
		}
		proof.Install, proof.Original = s.Install, s.Enabled
	} else if s.Install != proof.Install {
		return fmt.Errorf("商店安裝身分已變更，請人工核對")
	}
	a.mu.Lock()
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
	b := guardedStore{StoreBackend: device.StoreBackend{Android: target}, install: p.Install, original: p.Original, guard: func() error { return a.storeDisableGuard(target, p.GameSession) }}
	if p.Operation == "" {
		if err = b.guard(); err != nil {
			return err
		}
		var op playstore.Operation
		op, err = a.recovery.Disable(ctx, b, p.Game, true)
		if op.ID != "" && !playstore.Closed(op) {
			a.mu.Lock()
			a.storeAuthorizations[op.ID] = true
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
				_, err = a.recovery.Restore(ctx, b, op, true)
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
	if err := a.refreshRecovery(ctx); err != nil {
		return err
	}
	a.mu.Lock()
	var operations []playstore.Operation
	for _, op := range a.pending {
		if op.Device == target.Identity.ID && op.User == target.Identity.User && op.Session == target.Identity.Session && a.storeAuthorizations[op.ID] {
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
