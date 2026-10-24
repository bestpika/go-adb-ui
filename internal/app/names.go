package app

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/appname"
)

func (a *Application) cancelNamesLocked() {
	a.nameGeneration++
	if a.nameCancel != nil {
		a.nameCancel()
	}
}

func (a *Application) startName(c Command) error {
	if a.databaseFailed() {
		return fmt.Errorf("資料庫不可用，不查詢或保存名稱")
	}
	if !adb.Package(c.Package) {
		return fmt.Errorf("套件名稱無效")
	}
	a.mu.Lock()
	w, ok := a.workers[c.Serial]
	if !ok {
		w, ok = a.browsers[c.Serial]
	}
	v := a.views[c.Serial]
	if !ok || w.ctx.Err() != nil || v.Connection == "" || v.Identity.Session == "" {
		a.mu.Unlock()
		return fmt.Errorf("請先開啟裝置並核對身分")
	}
	if !a.settings.PlayConsent {
		a.mu.Unlock()
		return fmt.Errorf("請先同意 Google Play 名稱查詢")
	}
	if c.Kind == "auto-play-name" && (!a.settings.AutoPlayNames || !a.autoNameCandidateLocked(v, c.Package)) {
		a.mu.Unlock()
		return fmt.Errorf("自動查名條件已改變")
	}
	if a.nameBusy {
		a.mu.Unlock()
		return fmt.Errorf("名稱查詢進行中，請稍後再試")
	}
	a.nameBusy = true
	if a.nameChecks == nil {
		a.nameChecks = map[string]time.Time{}
	}
	a.nameChecks[c.Package] = time.Now()
	if len(a.nameChecks) > 10000 {
		oldest := c.Package
		for key, at := range a.nameChecks {
			if at.Before(a.nameChecks[oldest]) {
				oldest = key
			}
		}
		delete(a.nameChecks, oldest)
	}
	generation, connection, session := a.nameGeneration, v.Connection, v.Identity.Session
	v.NamePackage, v.NameStatus = c.Package, "正在向 Google Play 查詢名稱…"
	a.views[c.Serial] = v
	ctx, cancel := context.WithTimeout(w.ctx, 15*time.Second)
	a.nameCancel = cancel
	a.wg.Add(1)
	a.mu.Unlock()
	a.publish()
	go func() {
		defer a.wg.Done()
		defer cancel()
		text, err := a.play.Lookup(ctx, c.Package)
		a.mu.Lock()
		a.nameBusy = false
		a.nameCancel = nil
		current := a.views[c.Serial]
		live := a.workers[c.Serial].android == w.android || a.browsers[c.Serial].android == w.android
		if generation == a.nameGeneration && a.settings.PlayConsent && live && w.ctx.Err() == nil && current.Connection == connection && current.Identity.Session == session && a.closing == nil {
			if current.Names == nil {
				current.Names = map[string]appname.Name{}
			}
			n := current.Names[c.Package]
			n.Package = c.Package
			if err == nil {
				n.Play = text
				n.Source = "Google Play"
				n.At = time.Now()
				n.Detail = ""
				current.NameStatus = "已取得：" + text
			} else {
				n.Detail = "保留既有名稱；Google Play 查詢未完成：" + err.Error()
				current.NameStatus = n.Detail
			}
			current.Names[c.Package] = n
			a.views[c.Serial] = current
		}
		a.mu.Unlock()
		a.publish()
	}()
	return nil
}

// Candidates are independent of UI visibility, sorting and filtering.
func (a *Application) autoNames() {
	a.mu.Lock()
	if !a.settings.AutoPlayNames || !a.settings.PlayConsent || a.nameBusy || a.smoke || a.closing != nil || a.rebuilding || a.restartRequired || a.databaseError != "" {
		a.mu.Unlock()
		return
	}
	var candidates []Command
	for serial, v := range a.views {
		if !v.Opened || v.Connection == "" || v.State != "device" || v.BrowseStatus == "closing" {
			continue
		}
		names := map[string]appname.Name{}
		for p, n := range v.Names {
			names[p] = n
		}
		v.Names = names
		ci := a.catalogIndexLocked()
		decorateNames(&v, ci, a.features.Catalog.Aliases)
		a.decorateImportedLocked(&v)
		installed := map[string]bool{}
		for _, p := range v.Installed {
			installed[p.Package] = true
		}
		for _, r := range v.AppRanking {
			if r.Package == "" || !installed[r.Package] || r.PSS <= 0 || (r.Status != "valid" && r.Status != "partial") {
				continue
			}
			if v.Names[r.Package].Choice("").Text != r.Package {
				continue
			}
			if last := a.nameChecks[r.Package]; !last.IsZero() && time.Since(last) < time.Minute {
				continue
			}
			candidates = append(candidates, Command{Kind: "auto-play-name", Serial: serial, Package: r.Package})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		left, right := a.nameChecks[candidates[i].Package], a.nameChecks[candidates[j].Package]
		if !left.Equal(right) {
			return left.Before(right)
		}
		return candidates[i].Serial+"/"+candidates[i].Package < candidates[j].Serial+"/"+candidates[j].Package
	})
	a.mu.Unlock()
	if len(candidates) > 0 {
		_ = a.startName(candidates[0])
	}
}

func (a *Application) autoNameCandidateLocked(v View, pkg string) bool {
	if !v.Opened || v.Connection == "" || v.State != "device" || v.BrowseStatus == "closing" {
		return false
	}
	found := false
	for _, p := range v.Installed {
		found = found || p.Package == pkg
	}
	if !found {
		return false
	}
	names := make(map[string]appname.Name, len(v.Names))
	for p, n := range v.Names {
		names[p] = n
	}
	v.Names = names
	decorateNames(&v, a.catalogIndexLocked(), a.features.Catalog.Aliases)
	a.decorateImportedLocked(&v)
	if v.Names[pkg].Choice("").Text != pkg {
		return false
	}
	for _, r := range v.AppRanking {
		if r.Package == pkg && r.PSS > 0 && (r.Status == "valid" || r.Status == "partial") {
			return true
		}
	}
	return false
}
