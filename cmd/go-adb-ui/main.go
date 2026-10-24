package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"gioui.org/app"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/buildinfo"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/diagnostics"
	"github.com/bestpika/go-adb-ui/internal/ui"
)

func main() {
	directory := flag.String("data-dir", "", "隔離資料目錄")
	smoke := flag.Bool("smoke", false, "隔離 GUI 驗證，不連 ADB")
	seconds := flag.Int("smoke-seconds", 10, "隔離驗證視窗秒數")
	flag.Parse()
	go func() {
		if e := run(*directory, *smoke, *seconds); e != nil {
			fmt.Fprintln(os.Stderr, e)
			if !*smoke {
				_ = diagnostics.ShowError(e)
			}
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}
func run(directory string, smoke bool, seconds int) error {
	if smoke && directory == "" {
		return fmt.Errorf("隔離驗證必須指定 data-dir")
	}
	if smoke && (seconds < 1 || seconds > 600) {
		return fmt.Errorf("隔離驗證秒數無效")
	}
	if !smoke {
		unlock, err := application.LockAccount()
		if err != nil {
			return err
		}
		defer unlock()
	}
	if directory == "" {
		var e error
		directory, e = config.Directory()
		if e != nil {
			return e
		}
	}
	directory, e := filepath.Abs(directory)
	if e != nil {
		return e
	}
	unlock, e := application.Lock(directory)
	if e != nil {
		return e
	}
	defer unlock()
	logs := filepath.Join(directory, "logs")
	if e = os.MkdirAll(logs, 0700); e != nil {
		return e
	}
	logpath := filepath.Join(logs, "application.log")
	f, e := diagnostics.OpenLog(logpath, 2<<20, 3)
	if e != nil {
		return e
	}
	defer f.Close()
	slog.SetDefault(slog.New(slog.NewTextHandler(f, nil)))
	slog.Info("啟動", "版號", buildinfo.Label(), "隔離驗證", smoke)
	service, e := application.Open(directory, smoke)
	if e != nil {
		return e
	}
	defer service.Close()
	stopPower, e := application.WatchPower(service.PowerEvent)
	if e != nil {
		service.Emergency()
		slog.Error("電源通知不可用，已禁止新副作用", "錯誤", e)
	} else {
		defer stopPower()
	}
	var duration time.Duration
	if smoke {
		if seconds < 1 || seconds > 600 {
			return fmt.Errorf("隔離驗證秒數無效")
		}
		duration = time.Duration(seconds) * time.Second
	}
	return ui.Run(service, duration)
}
