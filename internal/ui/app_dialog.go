package ui

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/component"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
)

type appDialogState struct {
	open, menu, focusPending                                   bool
	pkg, serial, connection                                    string
	returnTo                                                   *widget.Clickable
	close, details, name, alias, trace, copy, play, track, add widget.Clickable
	options                                                    component.MenuState
	list                                                       widget.List
}

func (u *Window) openAppDialog(v application.View, pkg string, from *widget.Clickable) {
	u.appDialog = appDialogState{open: true, menu: pkg != "", focusPending: true, pkg: pkg, serial: v.Serial, connection: v.Connection, returnTo: from}
	if pkg != "" {
		u.beginPopup(from)
	}
	u.appDialog.list.Axis = layout.Vertical
	u.modalReturnFocus = nil
}
func (u *Window) closeAppDialog() {
	u.appDialog.open = false
	u.modalReturnFocus = u.appDialog.returnTo
}
func (u *Window) updateAppDialog(gtx layout.Context) {
	d := &u.appDialog
	v := u.current()
	if d.serial != v.Serial || d.connection != v.Connection {
		u.closeAppDialog()
		return
	}
	if d.menu {
		rows := []int{0, 2, 3, 5, 6}
		if canAddControl(v, d.pkg) {
			rows = append(rows, 7)
		}
		rows = append(rows, 9, 10)
		u.popupKeys(gtx, u.appMenuButtons(v), nil, &d.options.OptionList, rows)
		if u.popup.outside.Clicked(gtx) {
			u.closeAppDialog()
			return
		}
		for u.popup.surface.Clicked(gtx) {
		}
		if d.details.Clicked(gtx) {
			d.menu, d.focusPending = false, true
			return
		}
	}
	for u.modalOutside.Clicked(gtx) {
	}
	for u.modalSurface.Clicked(gtx) {
	}
	if d.close.Clicked(gtx) {
		u.closeAppDialog()
		return
	}
	if d.name.Clicked(gtx) {
		u.send(application.Command{Kind: "name", Serial: d.serial, Package: d.pkg})
		u.closeAppDialog()
		return
	}
	if d.alias.Clicked(gtx) {
		pkg, from := d.pkg, d.returnTo
		u.closeAppDialog()
		u.openAliasDialog(pkg, false, from)
		return
	}
	if d.add.Clicked(gtx) {
		if !canAddControl(v, d.pkg) {
			u.localMessage = "目前無法將此 App 加入批次清單，請重新核對裝置與安裝清單。"
			return
		}
		pkgs := slices.Clone(u.controlMembers(v))
		if !slices.Contains(pkgs, d.pkg) {
			pkgs = append(pkgs, d.pkg)
		}
		if u.saveControlMembers(v, pkgs) {
			u.closeAppDialog()
		}
		return
	}
	if d.copy.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(d.pkg))})
		u.closeAppDialog()
		return
	}
	if d.play.Clicked(gtx) {
		open := u.openPlay
		if open == nil {
			open = openPlayPackage
		}
		if err := open(d.pkg); err != nil {
			u.localMessage = "無法開啟瀏覽器：" + err.Error()
		}
		u.closeAppDialog()
		return
	}
	if d.trace.Clicked(gtx) {
		if traceActive(u.snapshot.Features.Traces[v.Serial]) {
			u.localMessage = "請先停止目前追蹤，再變更來源。"
			return
		}
		u.traceAll.Value = false
		u.traceSelected = cloneSelection([]string{d.pkg})
		u.traceTab = 0
		u.closeAppDialog()
		u.navigate(externalPage)
		return
	}
	if d.track.Clicked(gtx) {
		pkg := d.pkg
		u.closeAppDialog()
		u.packageEditor.SetText(pkg)
		u.navigate(2)
		return
	}
}
func (u *Window) appDialogPanel(gtx layout.Context) layout.Dimensions {
	d := &u.appDialog
	v := u.current()
	n := v.Names[d.pkg]
	chosen := u.nameChoice(v, d.pkg)
	if d.focusPending {
		if gtx.Focused(&d.close) {
			d.focusPending = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &d.close})
		}
	}
	rows := []layout.Widget{u.text(d.pkg), u.note("原名：" + chosen.Original + " · 名稱來源：" + chosen.Source), u.note(n.Detail)}
	if d.pkg == "" {
		rows = nil
	}
	if reason := appControlReason(v, d.pkg); d.pkg != "" && reason != "" {
		rows = append(rows, u.note("停用／恢復限制："+reason))
	}
	if d.pkg != "" && (v.SystemPackages[d.pkg] || v.SystemPackages == nil) {
		rows = append(rows, u.note("停止限制：系統 App 或分類尚未核對；其他安全限制會在確認前檢查。"))
	}
	for _, g := range v.AppRanking {
		if g.Package == d.pkg {
			rows = append(rows, u.heading("程序與用量品質"), u.note(g.Detail))
			for _, p := range g.Processes {
				rows = append(rows, u.text(fmt.Sprintf("PID %d · %s · PSS %s", p.PID, p.Name, mib(p.PSS))))
			}
		}
	}
	// Shared or unknown UID totals are never attributed to an individual App.
	for _, g := range v.AppRanking {
		if d.pkg == "" && g.Package == "" {
			rows = append(rows, u.note(fmt.Sprintf("未分配至個別 App：UID %d · PSS %s · %s", g.UID, mib(g.PSS), g.Detail)))
		}
	}
	title := chosen.Text + " · 程序與名稱詳情"
	if d.pkg == "" {
		title = "共用 UID 與未知歸屬用量"
	}
	return u.dialogFrame(gtx, u.heading(title), func(gtx layout.Context) layout.Dimensions {
		return material.List(u.theme, &d.list).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, rows[i])
		})
	}, u.button(&d.close, "關閉"))
}

func (u *Window) appMenuButtons(v application.View) []*widget.Clickable {
	d := &u.appDialog
	buttons := []*widget.Clickable{&d.details, &d.name, &d.alias, &d.track, &d.trace}
	if canAddControl(v, d.pkg) {
		buttons = append(buttons, &d.add)
	}
	return append(buttons, &d.copy, &d.play)
}
func canAddControl(v application.View, pkg string) bool {
	return v.Connection != "" && v.Opened && v.SystemPackages != nil && !device.AppControlCritical(pkg) && slices.ContainsFunc(v.Installed, func(p device.Installed) bool { return p.Package == pkg })
}
func (u *Window) appMenuPanel(gtx layout.Context) layout.Dimensions {
	d := &u.appDialog
	item := func(b *widget.Clickable, label string) layout.Widget {
		return component.MenuItem(u.theme, b, label).Layout
	}
	d.options.OptionList.Axis = layout.Vertical
	d.options.Options = []func(layout.Context) layout.Dimensions{
		item(&d.details, "程序與名稱詳情"), component.Divider(u.theme).Layout,
		item(&d.name, "查詢／重試 Play 名稱"), item(&d.alias, "自訂名稱"), component.Divider(u.theme).Layout,
		item(&d.track, "追蹤與歷史"), item(&d.trace, "帶入外部追蹤"), func(gtx layout.Context) layout.Dimensions {
			if !canAddControl(u.current(), d.pkg) {
				gtx = gtx.Disabled()
			}
			return item(&d.add, "加入批次清單")(gtx)
		}, component.Divider(u.theme).Layout,
		item(&d.copy, "複製套件 ID"), item(&d.play, "開啟 Google Play"),
	}
	return component.Menu(u.theme, &d.options).Layout(gtx)
}
