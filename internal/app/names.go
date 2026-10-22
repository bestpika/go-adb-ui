package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func (a *Application) startName(c Command) error {
	if a.databaseFailed() {
		return fmt.Errorf("救援模式不啟動 APK 傳輸或名稱快取")
	}
	if !adb.Package(c.Package) {
		return fmt.Errorf("套件名稱無效")
	}
	a.mu.Lock()
	w, ok := a.workers[c.Serial]
	v := a.views[c.Serial]
	settings := a.settings
	if !ok || v.Identity.Session == "" {
		a.mu.Unlock()
		return fmt.Errorf("請先開始監測")
	}
	if c.Kind != "play-name" {
		if settings.AAPT2 == "" {
			a.mu.Unlock()
			return fmt.Errorf("請先在設定驗證 AAPT2 路徑")
		}
		key := v.Identity.Session + "/" + c.Package
		if a.nameChecks == nil {
			a.nameChecks = map[string]time.Time{}
		}
		if checked := a.nameChecks[key]; !checked.IsZero() && time.Since(checked) < time.Minute {
			a.mu.Unlock()
			return nil
		}
	}
	if a.nameBusy {
		a.mu.Unlock()
		return fmt.Errorf("名稱查詢進行中，請稍後再試")
	}
	a.nameBusy = true
	if c.Kind != "play-name" {
		if len(a.nameChecks) >= 128 {
			var oldest string
			for key, at := range a.nameChecks {
				if oldest == "" || at.Before(a.nameChecks[oldest]) {
					oldest = key
				}
			}
			delete(a.nameChecks, oldest)
		}
		a.nameChecks[v.Identity.Session+"/"+c.Package] = time.Now()
	}
	// Copy the established identity before launching the background task.
	android := device.Android{Client: w.android.Client, Serial: w.android.Serial, Identity: v.Identity}
	initial := v.Names[c.Package]
	a.wg.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		ctx, cancel := context.WithTimeout(adb.WithPriority(w.ctx, adb.Background), time.Duration(settings.APKSeconds)*time.Second)
		defer cancel()
		var n appname.Name
		var e error
		if c.Kind == "play-name" {
			n = initial
			n.Package = c.Package
			n.Play, e = a.play.Lookup(ctx, c.Package)
			if n.Local == "" && n.Play != "" {
				n.Source = "Google Play"
			}
		} else {
			fetch := appname.Fetcher{Tool: appname.AAPT2{Path: settings.AAPT2, MaxBytes: settings.APKBytes}, Directory: filepath.Join(a.directory, "tmp"), Cache: recoveryRecords{a}, Bytes: settings.APKBytes, Timeout: time.Duration(settings.APKSeconds) * time.Second}
			n, e = fetch.Lookup(ctx, &android, c.Package)
			n.Play = initial.Play
		}
		a.mu.Lock()
		a.nameBusy = false
		current := a.views[c.Serial]
		if a.workers[c.Serial].android == w.android && current.Identity.Session == android.Identity.Session {
			if errors.Is(e, context.Canceled) {
				a.message = "名稱查詢已讓出裝置，保留既有名稱；可稍後重試"
				a.mu.Unlock()
				a.publish()
				return
			}
			if current.Names == nil {
				current.Names = map[string]appname.Name{}
			}
			current.Names[c.Package] = n
			a.views[c.Serial] = current
			if e != nil {
				a.message = "名稱查詢保留退路：" + e.Error()
			} else {
				a.message = "名稱已更新：" + c.Package
			}
		}
		a.mu.Unlock()
		a.publish()
	}()
	return nil
}
