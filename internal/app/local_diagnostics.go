package app

import (
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/bestpika/go-adb-ui/internal/buildinfo"
	"github.com/bestpika/go-adb-ui/internal/diagnostics"
)

type LocalDiagnostics struct {
	At                                                  time.Time
	Version, Runtime, Directory, LogPath, Log, LogError string
	Truncated, Emergency                                bool
}

// No command text or path comes from the UI. Diagnostics do not probe ADB or send HTTP.
func (a *Application) localDiagnostics() error {
	d := &LocalDiagnostics{At: time.Now(), Version: buildinfo.Label(), Runtime: runtime.Version(), Directory: a.directory, LogPath: filepath.Join(a.directory, "logs", "application.log"), Emergency: a.executor.Emergency.Load()}
	var err error
	d.Log, d.Truncated, err = diagnostics.Tail(d.LogPath, 64<<10)
	if os.IsNotExist(err) {
		d.LogError = "目前沒有本機日誌"
	} else if err != nil {
		d.LogError = "本次日誌無法讀取：" + err.Error()
	}
	a.mu.Lock()
	a.localDiagnostic = d
	a.mu.Unlock()
	return nil
}
