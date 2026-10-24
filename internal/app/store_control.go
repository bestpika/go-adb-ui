package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

// Both entry points carry the same proof and use the store recovery service.
func (a *Application) prepareManualStore(ctx context.Context, t *device.Android, connection string, enable, restore bool) (StoreConfirmation, error) {
	p := StoreConfirmation{Manual: true, Independent: true, Enable: enable, Token: playstore.NewID(), Serial: t.Serial, Device: t.Identity.ID, Session: t.Identity.Session, User: t.Identity.User, Connection: connection, Expires: time.Now().Add(30 * time.Second)}
	if err := a.refreshRecovery(ctx); err != nil {
		return p, err
	}
	st, err := (device.StoreBackend{Android: t}).Inspect(ctx)
	if err != nil {
		return p, err
	}
	p.State, p.Install, p.Original, p.ObservedEnabled = st, st.Install, st.Enabled, st.Enabled
	if !st.Installed || st.Hidden || st.Suspended || !st.ForegroundKnown || st.Foreground || !st.DefaultSupported || st.Enabled < 0 || st.Enabled > 4 {
		return p, fmt.Errorf("商店狀態或能力不足，請重新偵測")
	}
	a.mu.Lock()
	pending := append([]playstore.Operation(nil), a.pending...)
	a.mu.Unlock()
	for _, op := range pending {
		if op.Device != p.Device || op.User != p.User {
			continue
		}
		if p.Operation != "" || p.PreviousOperation != "" {
			return p, fmt.Errorf("商店紀錄衝突，請先核對操作紀錄")
		}
		if op.Install != st.Install {
			p.Operation, p.Original, p.Install = op.ID, op.Original, op.Install
			p.Game, p.Independent, p.ResolveInstall = op.Game, op.Independent(), true
			p.InstallChange = playstore.InstallationDifference(op, st)
			continue
		}
		if enable || restore {
			p.Operation, p.Original = op.ID, op.Original
			p.Game, p.Independent = op.Game, op.Independent()
			p.EnableCheck = op.Action == "enable"
			p.CheckEnabled = !p.EnableCheck && op.Independent() && st.Enabled <= 1
		} else {
			if !op.Independent() || op.Action != "" || st.Enabled > 1 {
				return p, fmt.Errorf("請先核對未結案商店紀錄，不重複停用")
			}
			p.PreviousOperation = op.ID
		}
	}
	if p.ResolveInstall {
		return p, nil
	}
	if restore && p.Operation == "" {
		return p, fmt.Errorf("商店沒有可信的停用原值")
	}
	if !enable && !restore && st.Enabled <= 1 {
		if err := a.storeDisableGuard(t, ""); err != nil {
			return p, err
		}
	}
	return p, nil
}

type manualStoreBackend struct {
	device.StoreBackend
	guard func() error
	state playstore.State
}

func (b manualStoreBackend) Inspect(ctx context.Context) (playstore.State, error) {
	if err := b.guard(); err != nil {
		return playstore.State{}, err
	}
	return b.StoreBackend.Inspect(ctx)
}
func (b manualStoreBackend) Set(ctx context.Context, value int) error {
	if err := b.guard(); err != nil {
		return err
	}
	current, err := b.StoreBackend.Inspect(ctx)
	if err != nil {
		return err
	}
	if current != b.state {
		return fmt.Errorf("商店派發前狀態已變更")
	}
	if err := b.guard(); err != nil {
		return err
	}
	return b.StoreBackend.Set(ctx, value)
}

func (a *Application) runManualStore(ctx context.Context, t *device.Android, p StoreConfirmation) (playstore.Operation, error) {
	var result playstore.Operation
	b := manualStoreBackend{StoreBackend: device.StoreBackend{Android: t}, state: p.State, guard: func() error {
		a.mu.Lock()
		v := a.views[t.Serial]
		live := a.client == t.Client && v.Connection == p.Connection && p.Connection != "" && v.Identity == t.Identity && v.Opened && v.BrowseStatus != "closing" && a.closing == nil
		a.mu.Unlock()
		if !live {
			return fmt.Errorf("商店確認的連線已改變")
		}
		if p.Operation == "" {
			if a.databaseFailed() {
				return fmt.Errorf("資料故障，禁止新商店操作")
			}
			if !p.Enable {
				return a.storeDisableGuard(t, "")
			}
		}
		return nil
	}}
	st, err := b.Inspect(ctx)
	if err != nil {
		return result, err
	}
	if st != p.State {
		return result, fmt.Errorf("確認後商店狀態或安裝身分已變更")
	}
	if err = a.refreshRecovery(ctx); err != nil {
		return result, err
	}
	a.mu.Lock()
	pending := append([]playstore.Operation(nil), a.pending...)
	a.mu.Unlock()
	if p.Operation != "" || p.PreviousOperation != "" {
		id := p.Operation
		if id == "" {
			id = p.PreviousOperation
		}
		found := false
		for _, op := range pending {
			if op.ID != id || op.Device != p.Device || op.User != p.User || op.Install != p.Install {
				continue
			}
			if p.PreviousOperation != "" {
				found = true
				_, err = a.recovery.CheckIndependentEnabled(ctx, b, op, p.ObservedEnabled, true)
				if err != nil {
					return result, err
				}
				break
			}
			if op.Original != p.Original {
				return result, fmt.Errorf("商店原值證據已改變")
			}
			if p.ResolveInstall {
				return a.recovery.ResolveInstallation(ctx, b, op, p.State, true)
			}
			if p.EnableCheck {
				return a.recovery.CheckEnable(ctx, b, op, true)
			}
			if p.CheckEnabled {
				return a.recovery.CheckIndependentEnabled(ctx, b, op, p.ObservedEnabled, true)
			}
			return a.recovery.Restore(ctx, b, op, true)
		}
		if p.Operation != "" {
			return result, fmt.Errorf("商店紀錄已改變，請重新確認")
		}
		if !found {
			return result, fmt.Errorf("舊商店紀錄已改變")
		}
	}
	if p.Enable {
		if st.Enabled <= 1 {
			return result, nil
		}
		return a.recovery.Enable(ctx, b, true)
	}
	if st.Enabled >= 2 {
		return result, nil
	}
	result, err = a.recovery.DisableIndependent(ctx, b, true)
	if result.ID != "" && !playstore.Closed(result) {
		a.mu.Lock()
		a.storeAuthorizations[result.ID] = true
		if a.storeConnections == nil {
			a.storeConnections = map[string]storeConnection{}
		}
		a.storeConnections[result.ID] = storeConnection{Identity: t.Identity, Connection: p.Connection}
		a.mu.Unlock()
	}
	return result, err
}
