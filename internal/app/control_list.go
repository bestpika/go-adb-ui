package app

import (
	"fmt"
	"maps"
	"slices"
)

// Editing a saved list is not consent to change any Android package state.
func (a *Application) saveControlList(c Command) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.views[c.Serial]
	if v.Identity.ID == "" || v.Identity.User < 0 || !v.Opened || v.Connection == "" || a.closing != nil {
		return fmt.Errorf("請先開啟並核對裝置")
	}
	if c.Text != v.Connection {
		return fmt.Errorf("清單目標連線已變更")
	}
	pkgs := slices.Clone(c.Packages)
	slices.Sort(pkgs)
	pkgs = slices.Compact(pkgs)
	next := a.settings
	next.ControlLists = maps.Clone(a.settings.ControlLists)
	if next.ControlLists == nil {
		next.ControlLists = map[string][]string{}
	}
	next.ControlLists[scope(v.Identity)] = pkgs
	if err := a.saveSettingsLocked(next); err != nil {
		return err
	}
	a.settings = next
	a.message = "批次清單已保存；尚未變更任何 App 狀態"
	return nil
}
