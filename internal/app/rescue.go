package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/bestpika/go-adb-ui/internal/store"
)

func rescueCommand(kind string) bool {
	switch kind {
	case "cancel-feature", "stop-trace":
		return true
	case "prepare-rebuild", "confirm-rebuild", "cancel-rebuild", "refresh-ranking":
		return true
	case "open-device", "refresh-installed", "cancel-installed", "cancel-name-visible", "prepare-tab-close", "confirm-tab-close", "cancel-tab-close":
		return true
	case "prepare-tool", "confirm-tool", "cancel-tool-confirmation", "cancel-tool-download", "tool-directory", "check-tool", "check-active-adb", "discover-services", "cancel-discovery", "connect-service":
		return true
	case "local-diagnostics", "scan", "monitor", "adb", "theme", "connect", "pair", "save-endpoint", "forget-endpoint", "prepare-store-restore", "confirm-store", "cancel-store", "export-recovery", "rescue-independent":
		return true
	}
	return false
}

func (a *Application) writeSample(ctx context.Context, sample store.Sample) error {
	return a.writeSamples(ctx, []store.Sample{sample})
}

func (a *Application) writeSamples(ctx context.Context, samples []store.Sample) error {
	if a.databaseFailed() {
		// Rescue mode is explicitly live-only; never fabricate persisted history.
		return nil
	}
	err := a.db.Samples(ctx, samples)
	a.databaseFault(err)
	return err
}

func (a *Application) databaseFailed() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.db == nil || a.databaseError != ""
}

func (a *Application) databaseFault(err error) {
	if err == nil || errors.Is(err, sql.ErrNoRows) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, store.ErrLimit) {
		return
	}
	a.executor.Emergency.Store(true)
	slog.Error("資料庫存取失敗", "錯誤", safeError(err))
	a.revokeAutomation("稽核故障，自動停止授權已解除")
	a.mu.Lock()
	defer a.mu.Unlock()
	if errors.Is(err, store.ErrQueueFull) || store.Busy(err) {
		// Do not publish here: a repository caller may hold the game-service mutex.
		a.message = "資料存取暫時繁忙，已撤銷停止／停用授權；本次未完成的要求不會自動重送"
	} else if a.databaseError == "" {
		a.databaseError = "執行期間資料庫不可用，已停止歷史寫入與新的停止／停用：" + err.Error()
	}
	a.stopConfirmation, a.storeConfirmation = nil, nil
	a.wirelessConfirmation = nil
	a.storeAuthorizations = map[string]bool{}
}

// The recovery service serializes this switch with any in-flight recovery operation.
// Database pointers remain immutable: monitoring goroutines never race a replacement.
func (a *Application) independentRecovery() error {
	if !a.databaseFailed() {
		return fmt.Errorf("資料庫仍可用，不能切換獨立復原")
	}
	if err := a.recovery.UseIndependent(); err != nil {
		return err
	}
	a.mu.Lock()
	a.storeAuthorizations = map[string]bool{}
	a.storeConfirmation = nil
	a.message = "已重新檢查獨立紀錄；請逐筆核對裝置並重新確認精確復原，不會自動操作"
	a.mu.Unlock()
	return a.refreshRecovery(a.ctx)
}

type recoveryRecords struct{ a *Application }

func (r recoveryRecords) Get(ctx context.Context, kind, key string, value any) error {
	if r.a.databaseFailed() {
		return fmt.Errorf("資料庫已故障，不能讀取名稱快取")
	}
	err := r.a.db.Get(ctx, kind, key, value)
	r.a.databaseFault(err)
	return err
}

func (r recoveryRecords) PutRecords(ctx context.Context, records []store.Record) error {
	if r.a.databaseFailed() {
		return fmt.Errorf("資料庫已故障，不能保存遊戲紀錄")
	}
	err := r.a.db.PutRecords(ctx, records)
	r.a.databaseFault(err)
	return err
}

func (r recoveryRecords) Put(ctx context.Context, kind, key string, value any) error {
	if r.a.databaseFailed() {
		return fmt.Errorf("資料庫已故障，請先明確切換獨立紀錄復原")
	}
	err := r.a.db.Put(ctx, kind, key, value)
	r.a.databaseFault(err)
	return err
}

func (r recoveryRecords) ListRecords(ctx context.Context, kind string, limit int) (map[string]json.RawMessage, error) {
	if r.a.databaseFailed() {
		return nil, fmt.Errorf("資料庫已故障，請先明確切換獨立紀錄復原")
	}
	values, err := r.a.db.ListRecords(ctx, kind, limit)
	r.a.databaseFault(err)
	return values, err
}
