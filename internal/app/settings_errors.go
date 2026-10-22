package app

import (
	"errors"
	"path/filepath"

	"github.com/bestpika/go-adb-ui/internal/config"
)

type settingsWriteError struct{ error }

// Caller holds a.mu. Report the failure only after releasing application and
// rule locks; revoking automation must not invert their lock order.
func (a *Application) saveSettingsLocked(next config.Settings) error {
	if err := config.Save(filepath.Join(a.directory, "settings.json"), next); err != nil {
		return &settingsWriteError{err}
	}
	a.settingsError = ""
	return nil
}

func (a *Application) settingsFault(err error) {
	var failure *settingsWriteError
	if !errors.As(err, &failure) {
		return
	}
	a.executor.Emergency.Store(true)
	a.revokeAutomation("設定檔保存失敗，須修復並重新啟動")
	a.mu.Lock()
	defer a.mu.Unlock()
	a.settingsError = "設定檔未保存：" + failure.Error()
	a.stopConfirmation, a.storeConfirmation, a.wirelessConfirmation = nil, nil, nil
	a.storeAuthorizations = map[string]bool{}
	a.resumeBlocked = true
	// Keep live monitoring and trusted recovery evidence. A settings write error
	// is not proof of SQLite corruption and must not select independent recovery.
}
