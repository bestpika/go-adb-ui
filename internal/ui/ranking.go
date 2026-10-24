package ui

import (
	"sort"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func (u *Window) rankingRows(v application.View) []layout.Widget {
	if len(v.Installed) == 0 {
		u.pruneRankButtons(v.AppRanking)
	}
	if u.rankButtons == nil {
		u.rankButtons = map[string]*widget.Clickable{}
		u.rankTargetButtons = map[string]*widget.Clickable{}
	}
	rows := []layout.Widget{u.helpLabel(material.CheckBox(u.theme, &u.rankByName, "依名稱排序").Layout, "ranking-sort", "未勾選依 PSS 由高到低；點資料列可展開程序。"), func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Right: 48}.Layout(gtx, u.tableRow(u.note("App／完整套件"), u.numeric("PSS"), u.note("資料狀態")))
	}}
	groups := append([]device.RankedApp(nil), v.AppRanking...)
	name := func(g device.RankedApp) string {
		if g.Package == "" {
			return g.Key
		}
		return u.nameChoice(v, g.Package).Text
	}
	if u.rankByName.Value {
		sort.SliceStable(groups, func(i, j int) bool { return name(groups[i]) < name(groups[j]) })
	} else {
		sort.SliceStable(groups, func(i, j int) bool { return groups[i].PSS > groups[j].PSS })
	}
	for _, g := range groups {
		if u.rankButtons[g.Key] == nil {
			u.rankButtons[g.Key] = &widget.Clickable{}
		}
		if !strings.Contains(strings.ToLower(name(g)+" "+g.Package), strings.ToLower(u.search.Text())) {
			continue
		}
		value := "缺值"
		if g.Status == "valid" || g.Status == "partial" || g.Status == "shared_uid" || g.Status == "unknown" {
			value = mib(g.PSS)
		}
		row := func(gtx layout.Context) layout.Dimensions {
			style := material.ButtonLayout(u.theme, u.rankButtons[g.Key])
			style.Background, style.CornerRadius = u.colors().surface, 6
			d := style.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(12).Layout(gtx, u.tableRow(u.stack(u.text(name(g)), u.note(g.Package)), u.numeric(value), u.note(statusLabel(g.Status))))
			})
			u.actionTooltip(gtx, u.rankButtons[g.Key], "開啟程序明細", true)
			return d
		}
		if g.Status == "valid" {
			row = u.visibleName(v, g.Package, row)
		}
		if g.Status == "valid" {
			if u.rankTargetButtons[g.Package] == nil {
				u.rankTargetButtons[g.Package] = &widget.Clickable{}
			}
			main := row
			row = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, main),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8}.Layout(gtx, u.iconButton(u.rankTargetButtons[g.Package], iconAdd, "追蹤／核對："+g.Package))
					}))
			}
		} else {
			main := row
			row = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 48}.Layout(gtx, main)
			}
		}
		rows = append(rows, row)
	}
	if len(groups) == 0 {
		rows = append(rows, u.note("尚無排行，請開始監測並等待採樣。"))
	}
	return rows
}

func (u *Window) pruneRankButtons(groups []device.RankedApp) {
	keep, targets := map[string]bool{}, map[string]bool{}
	for _, g := range groups {
		keep[g.Key] = true
		if g.Status == "valid" && g.Package != "" {
			targets[g.Package] = true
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
}
