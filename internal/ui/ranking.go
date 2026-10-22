package ui

import (
	"fmt"
	"sort"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func (u *Window) rankingRows(v application.View) []layout.Widget {
	if u.rankButtons == nil {
		u.rankButtons = map[string]*widget.Clickable{}
		u.rankTargetButtons = map[string]*widget.Clickable{}
	}
	rows := []layout.Widget{material.CheckBox(u.theme, &u.rankByName, "依名稱排序；取消則依 PSS 由高到低").Layout}
	groups := append([]device.RankedApp(nil), v.AppRanking...)
	name := func(g device.RankedApp) string {
		if g.Package == "" {
			return g.Key
		}
		n := v.Names[g.Package]
		n.Package = g.Package
		return n.Display(u.snapshot.Settings.Aliases[fmt.Sprintf("%s/%d/%s", v.Identity.ID, v.Identity.User, g.Package)])
	}
	if u.rankByName.Value {
		sort.SliceStable(groups, func(i, j int) bool { return name(groups[i]) < name(groups[j]) })
	}
	keep, targets := map[string]bool{}, map[string]bool{}
	for _, g := range groups {
		keep[g.Key] = true
		if u.rankButtons[g.Key] == nil {
			u.rankButtons[g.Key] = &widget.Clickable{}
		}
		row := material.Button(u.theme, u.rankButtons[g.Key], fmt.Sprintf("%s｜%s｜%s：程序明細", name(g), mib(g.PSS), g.Status)).Layout
		if g.Status == "valid" {
			row = u.visibleName(v, g.Package, row)
		}
		rows = append(rows, row)
		if g.Status == "valid" {
			targets[g.Package] = true
			if u.rankTargetButtons[g.Package] == nil {
				u.rankTargetButtons[g.Package] = &widget.Clickable{}
			}
			rows = append(rows, material.Button(u.theme, u.rankTargetButtons[g.Package], "填入此套件至追蹤／手動核對頁；不直接停止").Layout)
		}
		if u.rankExpanded == g.Key {
			rows = append(rows, u.text(fmt.Sprintf("套件 %s／使用者 %d／UID %d\n%s", g.Package, g.User, g.UID, g.Detail)))
			for _, p := range g.Processes {
				rows = append(rows, u.text(fmt.Sprintf("PID %d｜%s｜PSS %s｜生命週期 %s｜明確套件 %v", p.PID, p.Name, mib(p.PSS), p.Start, p.Packages)))
			}
		}
	}
	for key := range u.rankButtons {
		if !keep[key] {
			delete(u.rankButtons, key)
		}
	}
	for pkg := range u.rankTargetButtons {
		if !targets[pkg] {
			delete(u.rankTargetButtons, pkg)
		}
	}
	return rows
}
