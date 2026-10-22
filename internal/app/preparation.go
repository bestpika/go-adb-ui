package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/automation"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/device"
)

type PrepCandidate struct {
	Package, Install, Session, Detail string
	PSS                               int64
	Expires                           time.Time
}

func (a *Application) preparationGuard(target *device.Android, pkg string) error {
	if err := a.stopGuard(target, pkg); err != nil {
		return err
	}
	if a.executor.Emergency.Load() {
		return fmt.Errorf("已緊急停用")
	}
	v, s, _ := a.ruleSnapshot(target.Serial)
	if v.Identity != target.Identity || !slices.Contains(s.Rules[scope(v.Identity)].Allowed, pkg) {
		return fmt.Errorf("遊戲準備只允許目前連線的允許清單套件")
	}
	for _, r := range v.Apps {
		if r.Package == pkg && r.Status == "valid" && r.PSS != nil && fresh(r.Started, time.Now(), config.Period(s.AppSeconds)) {
			return nil
		}
	}
	return fmt.Errorf("缺少新鮮、可靠的指定 App 採樣")
}

func (a *Application) previewPreparation(c Command) error {
	target, parent, err := a.stopTarget(c.Serial)
	if err != nil {
		return err
	}
	v, s, _ := a.ruleSnapshot(c.Serial)
	ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Safety), 20*time.Second)
	defer cancel()
	candidates := make([]PrepCandidate, 0, len(s.Rules[scope(v.Identity)].Allowed))
	for _, pkg := range s.Rules[scope(v.Identity)].Allowed {
		entry := PrepCandidate{Package: pkg, Session: target.Identity.Session, Expires: time.Now().Add(30 * time.Second)}
		checkErr := a.preparationGuard(target, pkg)
		if checkErr == nil {
			var p device.Package
			var fg map[string]bool
			p, fg, checkErr = target.StopSafety(ctx, pkg)
			if checkErr == nil && fg[pkg] {
				checkErr = fmt.Errorf("前景 App 不列入遊戲準備候選")
			}
			if checkErr == nil {
				attempts, e := a.recentAttempts(ctx, target, 0)
				checkErr = e
				if e == nil {
					checkErr = automation.Limit(attempts, automation.FromSafety(s.Safety), pkg, time.Now())
				}
			}
			if checkErr == nil {
				checkErr = a.preparationGuard(target, pkg)
			}
			if checkErr == nil {
				entry.Install = p.Install
			}
		}
		if checkErr != nil {
			entry.Detail = checkErr.Error()
		}
		for _, r := range v.Apps {
			if r.Package == pkg && r.PSS != nil {
				entry.PSS = *r.PSS
			}
		}
		candidates = append(candidates, entry)
		if ctx.Err() != nil {
			break
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	current := a.views[c.Serial]
	if current.Identity != target.Identity || parent.Err() != nil {
		return fmt.Errorf("連線已變更，預覽失效")
	}
	current.Preparation = candidates
	a.views[c.Serial] = current
	a.message = "遊戲準備僅供預覽；必須逐一核對確認，沒有一鍵全關"
	return nil
}

func (a *Application) preparationPreview(target *device.Android, pkg, install string) error {
	if err := a.preparationGuard(target, pkg); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.views[target.Serial].Preparation {
		if p.Package == pkg && p.Session == target.Identity.Session && p.Detail == "" && p.Install != "" && (install == "" || install == p.Install) && time.Now().Before(p.Expires) {
			return nil
		}
	}
	return fmt.Errorf("遊戲準備預覽已失效，請重新預覽")
}
