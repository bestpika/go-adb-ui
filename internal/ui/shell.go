package ui

import (
	"fmt"
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/bestpika/go-adb-ui/internal/buildinfo"
)

func (u *Window) layout(gtx layout.Context) layout.Dimensions {
	u.nameRequested = false
	u.applyTheme()
	u.beginTooltips(gtx)
	u.anchorWrites = u.anchorWrites[:0]
	paint.Fill(gtx.Ops, u.colors().background)
	d := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.header),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.snapshot.DatabaseError == "" && u.snapshot.SettingsError == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 16, Right: 16, Top: 6, Bottom: 6}.Layout(gtx, u.label("安全限制生效：禁止新副作用，請查看內容區錯誤與復原指引。", 13, u.colors().warning))
		}),
		layout.Flexed(1, u.contentLayers),
	)
	u.layoutTooltip(gtx)
	return d
}

func (u *Window) header(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if gtx.Constraints.Max.X >= gtx.Dp(1000) || u.modalOpen() {
					return layout.Dimensions{}
				}
				return u.iconButton(&u.menuButton, iconMenu, "開啟／關閉導覽選單")(gtx)
			}),
			layout.Flexed(1, u.label("Go ADB UI", 18, u.theme.Palette.Fg)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.modalOpen() {
					gtx = gtx.Disabled()
				}
				return u.themeAction()(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				count := 0
				for _, operation := range u.snapshot.Pending {
					if operation.RequiresRecovery() {
						count++
					}
				}
				if count == 0 {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 8}.Layout(gtx, u.safety(&u.recoveryPage, iconRestore, fmt.Sprintf("待處理 %d", count), "前往待處理清單；仍須逐筆核對並確認"))
			}),
			layout.Rigid(u.safety(&u.emergency, iconStop, "緊急停用", "立即禁止新的停止與 App 停用；不會啟用已停用的項目")))
	})
}

func abbreviated(s string, limit int) string {
	r := []rune(s)
	if len(r) > limit {
		return string(r[:limit-1]) + "…"
	}
	return s
}

type navigationItem struct {
	Heading string
	Page    int
}

func navigationItems(device bool) []navigationItem {
	if device {
		return []navigationItem{
			{Heading: "裝置與 App"},
			{Page: 0},
			{Page: appsPage},
			{Page: storePage},
			{Page: playStorePage},
			{Heading: "保護與自動化"},
			{Page: 4},
			{Page: 3},
			{Heading: "紀錄查詢"},
			{Page: 2},
			{Page: externalPage},
		}
	}
	return []navigationItem{
		{Heading: "紀錄與資料"},
		{Page: externalPage},
		{Page: catalogPage},
		{Heading: "設定與診斷"},
		{Page: 5},
		{Page: 6},
		{Page: 7},
		{Page: appearancePage},
		{Page: githubPage},
		{Page: 8},
	}
}

func (u *Window) navigation(gtx layout.Context) layout.Dimensions {
	paint.FillShape(gtx.Ops, u.colors().sidebar, clip.Rect{Max: gtx.Constraints.Max}.Op())
	items := navigationItems(u.activeTab != "")
	return layout.Inset{Top: 12, Bottom: 8, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return material.List(u.theme, &u.sideList).Layout(gtx, len(items), func(gtx layout.Context, i int) layout.Dimensions {
			item := items[i]
			if item.Heading != "" {
				inset := layout.Inset{Top: 12, Bottom: 4, Left: 8}
				if i == 0 {
					inset.Top = 0
				}
				return inset.Layout(gtx, u.note(item.Heading))
			}
			return u.navigationChoice(item.Page)(gtx)
		})
	})
}

func (u *Window) content(gtx layout.Context, rows []layout.Widget) layout.Dimensions {
	return layout.Inset{Top: 12, Bottom: 12, Left: 20, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		heights := make([]int, len(rows))
		return material.List(u.theme, &u.list).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
			y := -u.list.Position.Offset
			for j := u.list.Position.First; j < i; j++ {
				y += heights[j]
			}
			previous := u.anchorOrigin
			u.anchorOrigin = u.pageOrigin.Add(image.Pt(gtx.Dp(20), gtx.Dp(12)+y))
			d := layout.Inset{Bottom: 8, Right: 4}.Layout(gtx, rows[i])
			heights[i] = d.Size.Y
			u.anchorOrigin = previous
			return d
		})
	})
}

func (u *Window) deviceSelectorRows() []layout.Widget {
	rows := []layout.Widget{u.helpHeading("device-select", "選擇裝置", "只切換查看範圍，不開始監測或恢復授權。"), u.iconPrimary(&u.scan, iconRefresh, "偵測裝置")}
	for _, v := range u.snapshot.Devices {
		if u.deviceButtons == nil {
			u.deviceButtons = map[string]*widget.Clickable{}
		}
		if u.deviceButtons[v.Serial] == nil {
			u.deviceButtons[v.Serial] = &widget.Clickable{}
		}
		rows = append(rows, u.choice(u.deviceButtons[v.Serial], statusParts(v.Model, v.Serial, fmt.Sprintf("使用者 %d", v.Identity.User), statusLabel(v.State)), u.selected == v.Serial))
	}
	if len(u.snapshot.Devices) == 0 {
		rows = append(rows, u.connectionHelp())
	}
	return rows
}

func (u *Window) pageTitle() layout.Widget {
	if u.page == homePage {
		return u.label("所有裝置及連線", unit.Sp(24), u.theme.Palette.Fg)
	}
	return u.label(pages[u.page], unit.Sp(24), u.theme.Palette.Fg)
}

func (u *Window) rows() []layout.Widget {
	rows := []layout.Widget{u.pageTitle()}
	if c := u.snapshot.Closing; c != nil {
		rows = append(rows, u.card(u.heading("正在安全結束"), u.text(c.Message)))
		if c.Phase == "blocked" {
			rows = append(rows, u.safety(&u.exitReturn, iconRestore, "返回處理復原", "返回程式處理未結案復原"), u.safety(&u.exitForce, iconWarning, "雙擊確定離開", "尚未復原；500 毫秒內連續兩次確定才離開"))
		}
		return rows
	}
	return u.ordinaryRows()
}

func (u *Window) ordinaryRows() []layout.Widget {
	var rows []layout.Widget
	if u.page != appsPage && u.page != catalogPage {
		rows = append(rows, u.pageTitle())
	}
	if u.localMessage != "" {
		rows = append(rows, u.note(u.localMessage))
	}
	if u.snapshot.Message != "" {
		rows = append(rows, u.note(u.snapshot.Message))
	}
	if u.snapshot.SettingsError != "" {
		rows = append(rows, u.card(u.text(u.snapshot.SettingsError), u.text("已撤權並停用自動重連；仍可精確復原。修復保存不解除急停，復原後請重啟。")))
	}
	if u.snapshot.DatabaseError != "" {
		rows = append(rows, u.card(u.text(u.snapshot.DatabaseError), u.text("歷史暫停寫入；禁止新停止 App 或停用商店。不覆寫原資料，復原須核對可信獨立紀錄。")))
		if !u.snapshot.Rebuilding && !u.snapshot.RestartRequired {
			rows = append(rows, u.iconAction(&u.rebuildDatabase, iconRestore, "重建資料庫", "清除全部資料庫紀錄，不留備份；完成後重新啟動", false, false))
		}
	}
	if u.snapshot.Rebuilding || u.snapshot.RestartRequired {
		return rows
	}
	v := u.current()
	if v.Serial == "" && (u.page > 0 && u.page < 5 || u.page == storePage || u.page == playStorePage) {
		rows = append(rows, u.card(u.text("請先開啟裝置標籤；尚未連接請至設定的連線分類。")))
	}
	var body []layout.Widget
	switch u.page {
	case homePage:
		body = u.homeRows()
	case 0:
		if u.current().Serial != "" {
			body = []layout.Widget{u.deviceCard(u.current())}
		} else {
			body = []layout.Widget{u.text("請由所有裝置頁開啟裝置標籤。")}
		}
	case 1:
		body = u.analysisRows(v)
	case 2:
		body = u.trackingRows(v)
	case 3:
		body = u.ruleRows(v)
	case 4:
		body = u.gameRows(v)
	case 5, 6, 7, appearancePage, githubPage:
		body = u.unifiedSettingsRows(v)
	case 8:
		body = append([]layout.Widget{u.heading("關於"), u.text(buildinfo.Label()), u.helpRow("font-license", "芫荽 v1.020 · SIL OFL 1.1", iansuiLicense)}, u.diagnosticRows(v)...)
	case appsPage:
		body = u.installedRows(v)
	case storePage:
		body = u.controlRows(v)
	case playStorePage:
		body = u.storeRows(v)
	case externalPage:
		body = u.externalRows(v)
	case catalogPage:
		body = u.catalogRows()
	}
	return append(rows, body...)
}
