package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

func (a *Application) gameCommand(c Command) error {
	target, parent, err := a.stopTarget(c.Serial)
	if err != nil {
		return err
	}
	id := target.Identity
	ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Safety), 20*time.Second)
	defer cancel()
	if err = target.Verify(ctx); err != nil {
		return err
	}
	switch c.Kind {
	case "game-start":
		if !adb.Package(c.Package) {
			return fmt.Errorf("請選擇遊戲套件")
		}
		p, err := target.Package(ctx, c.Package)
		if err != nil {
			return err
		}
		if !p.Installed || p.Hidden || p.Suspended {
			return fmt.Errorf("此使用者無法使用該遊戲")
		}
		a.mu.Lock()
		k := scope(id)
		if !slices.Contains(a.settings.Protected[k], c.Package) {
			a.settings.Protected[k] = append(a.settings.Protected[k], c.Package)
		}
		a.mu.Unlock()
		if err = a.save(); err != nil {
			return err
		}
		if err = a.games.Start(ctx, id.ID, id.User, id.Session, c.Package); err != nil {
			return err
		}
	case "game-end":
		if err = a.restoreStoreScope(ctx, target, true); err != nil {
			return err
		}
		a.mu.Lock()
		pending := false
		for _, op := range a.pending {
			if op.Device == id.ID && op.User == id.User && !op.Independent() {
				pending = true
			}
		}
		a.mu.Unlock()
		if pending {
			return fmt.Errorf("請先核對並完成商店復原，再結束遊戲")
		}
		if err = a.games.End(ctx, id.ID, id.User, id.Session, false); err != nil {
			return err
		}
	case "game-mark":
		if err = a.games.Mark(ctx, id.ID, id.User, id.Session, c.Text, "使用者手動標記；非自動判定原因"); err != nil {
			return err
		}
		if c.Text == "reward-failed" {
			if err = a.restoreAuthorized(ctx, target); err != nil {
				return fmt.Errorf("已保存領獎異常限制；商店仍需復原：%w", err)
			}
		}
	case "game-reset-block":
		if err = a.games.ResetBlock(ctx, id.ID, id.User, c.Package, c.Confirmed); err != nil {
			return err
		}
	}
	a.mu.Lock()
	a.message = "遊戲紀錄已保存；不自動重啟遊戲、不保證 Android 保活或廣告領獎"
	a.mu.Unlock()
	return nil
}

func (a *Application) activeGame(device string, user int, pkg string) bool {
	if a.games == nil {
		return false
	}
	for _, g := range a.games.Snapshot() {
		if g.Device == device && g.User == user && g.Current != nil && g.Current.Status == "active" && g.Current.Package == pkg {
			return true
		}
	}
	return false
}
