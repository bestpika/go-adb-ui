package ui

import (
	"fmt"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
)

// 子功能及唯讀詳情共用單層容器，固定原始裝置與套件，不沿用背景草稿。
type subfunctionDialog struct {
	identity                             device.Identity
	kind, title, serial, connection, pkg string
	owner                                *deviceUI
	from                                 *widget.Clickable
	close                                widget.Clickable
	list                                 widget.List
	details                              []string
	focusPending                         bool
	reset                                doubleConfirm
}

func (u *Window) openSubfunction(kind, title string, v application.View, pkg string, from *widget.Clickable, details ...string) {
	u.subfunction = &subfunctionDialog{kind: kind, title: title, serial: v.Serial, connection: v.Connection, identity: v.Identity, pkg: pkg, owner: u.deviceUI, from: from, details: details, focusPending: true}
	u.subfunction.list.Axis = layout.Vertical
	u.modalReturnFocus = nil
}

func (u *Window) closeSubfunction() {
	if s := u.subfunction; s != nil {
		u.modalReturnFocus = s.from
	}
	u.subfunction = nil
}

func (u *Window) subfunctionView() (application.View, bool) {
	s := u.subfunction
	if s == nil || s.owner != u.deviceUI {
		return application.View{}, false
	}
	for _, v := range u.snapshot.Devices {
		if v.Serial == s.serial {
			return v, v.Connection == s.connection && v.Identity == s.identity
		}
	}
	return application.View{}, s.serial == ""
}

func (u *Window) subfunctionAllows(b *widget.Clickable) bool {
	s := u.subfunction
	if s == nil || u.confirmationKey() != "" || u.snapshot.Closing != nil {
		return false
	}
	switch s.kind {
	case "tracking":
		return b == &u.importOpen || b == &u.lookupPlay || b == &u.saveAlias || b == &u.prepareStop
	case "root":
		return b == &u.rootMemory
	case "preparation":
		if u.prepButtons == nil {
			u.prepButtons = map[string]*widget.Clickable{}
		}
		if b == &u.preparation || b == &u.resetReward {
			return true
		}
		for _, p := range u.prepButtons {
			if p == b {
				return true
			}
		}
	}
	return false
}

func (u *Window) updateSubfunction(gtx layout.Context) {
	s := u.subfunction
	v, valid := u.subfunctionView()
	if !valid {
		u.closeSubfunction()
		return
	}
	for u.modalOutside.Clicked(gtx) {
	}
	for u.modalSurface.Clicked(gtx) {
	}
	if s.close.Clicked(gtx) {
		u.closeSubfunction()
		return
	}
	if s.kind == "tracking" {
		if u.importOpen.Clicked(gtx) {
			u.closeSubfunction()
			u.importOpen.Click()
			u.updateNameImport(gtx)
			u.importReturn = s.from
			return
		}
		if u.saveAlias.Clicked(gtx) {
			u.closeSubfunction()
			u.openAliasDialog(s.pkg, false, s.from)
			return
		}
		if u.lookupPlay.Clicked(gtx) {
			u.send(application.Command{Kind: "play-name", Serial: s.serial, Package: s.pkg})
		}
		if u.prepareStop.Clicked(gtx) {
			u.closeSubfunction()
			if u.send(application.Command{Kind: "prepare-stop", Serial: s.serial, Package: s.pkg}) {
				u.confirmationReturn = s.from
			}
			return
		}
	}
	if s.kind == "root" && u.rootMemory.Clicked(gtx) {
		u.closeSubfunction()
		if u.send(application.Command{Kind: "prepare-root-memory", Serial: s.serial, Package: s.pkg}) {
			u.confirmationReturn = s.from
		}
		return
	}
	if s.kind == "preparation" {
		if u.preparation.Clicked(gtx) {
			u.send(application.Command{Kind: "game-preparation", Serial: s.serial})
		}
		for pkg, b := range u.prepButtons {
			if b.Clicked(gtx) {
				for _, p := range v.Preparation {
					if p.Package == pkg && p.Install != "" && p.Detail == "" {
						u.closeSubfunction()
						if u.send(application.Command{Kind: "prepare-prep-stop", Serial: s.serial, Package: pkg}) {
							u.confirmationReturn = s.from
						}
						return
					}
				}
			}
		}
		s.reset.observe(s.serial + "/" + s.connection + "/" + s.pkg)
		if u.resetReward.Clicked(gtx) && s.reset.accept(gtx.Now, s.serial+"/"+s.connection+"/"+s.pkg) {
			if u.send(application.Command{Kind: "game-reset-block", Serial: s.serial, Package: s.pkg, Confirmed: true}) {
				u.closeSubfunction()
			}
		}
	}
}

func (u *Window) subfunctionRows(gtx layout.Context) []layout.Widget {
	s := u.subfunction
	v, _ := u.subfunctionView()
	rows := []layout.Widget{}
	if s.serial != "" {
		rows = append(rows, u.note(fmt.Sprintf("裝置 %s · 使用者 %d", s.serial, v.Identity.User)))
	}
	if s.pkg != "" {
		rows = append(rows, u.text(s.pkg))
	}
	for _, d := range s.details {
		rows = append(rows, u.text(d))
	}
	if u.localMessage != "" {
		rows = append(rows, u.text(u.localMessage))
	}
	if u.snapshot.Message != "" {
		rows = append(rows, u.note(u.snapshot.Message))
	}
	if v.Error != "" {
		rows = append(rows, u.text(v.Error))
	}
	switch s.kind {
	case "tracking":
		n := v.Names[s.pkg]
		rows = append(rows, u.actions(u.button(&u.importOpen, "匯入名稱與圖示"), u.button(&u.lookupPlay, "查詢 Play 名稱"), u.button(&u.saveAlias, "編輯共用自訂名稱")))
		if n.Imported != "" {
			rows = append(rows, u.note("HTML 名稱："+n.Imported))
		}
		if n.Play != "" {
			rows = append(rows, u.note("Play 名稱："+n.Play))
		}
		if n.Detail != "" {
			rows = append(rows, u.note(n.Detail))
		}
		rows = append(rows, u.safety(&u.prepareStop, iconStop, "準備停止 App", "只核對此套件；下一步仍須確認"))
	case "root":
		rows = append(rows, u.text("只讀 RSS、換出與 zRAM0，每台間隔至少 60 秒；可能要求手機 root 授權。不執行 adb root、不改設定、不作為停止依據。"), u.button(&u.rootMemory, "查一次 root 補充"))
		if r := v.Root; r != nil {
			rows = append(rows, u.note(statusParts(r.At.Local().Format("15:04:05"), r.Package, statusLabel(r.Status), r.Detail)))
			for _, p := range r.Processes {
				rows = append(rows, u.text(fmt.Sprintf("PID %d · RSS %s · 換出 %s", p.PID, optionalMiB(p.RSS), optionalMiB(p.Swap))))
			}
			rows = append(rows, u.text("zRAM0 原始 "+optionalMiB(r.ZRAMOriginal)+"／壓縮 "+optionalMiB(r.ZRAMCompressed)+"／實占 "+optionalMiB(r.ZRAMUsed)))
		}
	case "preparation":
		rows = append(rows, u.note("只列允許且新鮮的安全背景 App；逐次確認，30 秒失效，冷卻與限次不變。"), u.button(&u.preparation, "預覽候選，不停止 App"))
		if u.prepButtons == nil {
			u.prepButtons = map[string]*widget.Clickable{}
		}
		for _, p := range v.Preparation {
			rows = append(rows, u.text(statusParts(p.Package, mib(p.PSS), p.Detail)))
			if p.Install != "" && p.Detail == "" {
				if u.prepButtons[p.Package] == nil {
					u.prepButtons[p.Package] = new(widget.Clickable)
				}
				rows = append(rows, u.safety(u.prepButtons[p.Package], iconStop, "準備停止 App", p.Package))
			}
		}
		rows = append(rows, u.text("結束遊戲後才可重設領獎異常限制；只解除此遊戲限制，不啟用商店阻擋。"), u.safety(&u.resetReward, iconWarning, s.reset.label(gtx), "500 毫秒內雙擊才重設目前遊戲的領獎限制"))
	}
	return rows
}

func (u *Window) subfunctionPanel(gtx layout.Context) layout.Dimensions {
	s := u.subfunction
	if s.focusPending {
		gtx.Execute(key.FocusCmd{Tag: &s.close})
		s.focusPending = false
	}
	rows := u.subfunctionRows(gtx)
	return u.dialogFrame(gtx, u.heading(s.title), func(gtx layout.Context) layout.Dimensions {
		return material.List(u.theme, &s.list).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions { return layout.Inset{Bottom: 8}.Layout(gtx, rows[i]) })
	}, u.button(&s.close, "關閉"))
}

func (u *Window) updateSubfunctionTriggers(gtx layout.Context) bool {
	for serial, b := range u.deviceDetailButtons {
		if b.Clicked(gtx) {
			for _, v := range u.snapshot.Devices {
				if v.Serial == serial {
					u.openSubfunction("details", "採樣明細", v, "", b, "完整型號："+v.Model, "商店狀態以待復原清單為準。", timingText("總覽", time.Duration(u.snapshot.Settings.OverviewSeconds)*time.Second, v.OverviewTiming), timingText("指定 App", time.Duration(u.snapshot.Settings.AppSeconds)*time.Second, v.AppTiming), timingText("排行", time.Duration(u.snapshot.Settings.RankingSeconds)*time.Second, v.RankingTiming))
					return true
				}
			}
		}
	}
	for i := range u.advanced {
		if u.advanced[i].Clicked(gtx) {
			kinds, titles := []string{"tracking", "root", "preparation"}, []string{"名稱、別名與手動停止", "選用 root 唯讀補充", "遊戲前準備與限制重設"}
			pkg := u.packageEditor.Text()
			if i == 2 {
				pkg = u.gamePackage.Text()
			}
			u.openSubfunction(kinds[i], titles[i], u.current(), pkg, &u.advanced[i])
			return true
		}
	}
	for key, b := range u.rankButtons {
		if b.Clicked(gtx) {
			for _, g := range u.current().AppRanking {
				if g.Key == key {
					details := []string{fmt.Sprintf("使用者 %d／UID %d\n%s", g.User, g.UID, g.Detail)}
					for _, p := range g.Processes {
						details = append(details, fmt.Sprintf("PID %d｜%s｜PSS %s｜生命週期 %s｜明確套件 %v", p.PID, p.Name, mib(p.PSS), p.Start, p.Packages))
					}
					u.openSubfunction("details", "程序明細", u.current(), g.Package, b, details...)
					return true
				}
			}
		}
	}
	if p := u.snapshot.HistoryPlot; p != nil {
		for _, m := range p.Markers {
			if b := u.historyMarkerButtons[m.ID]; b != nil && b.Clicked(gtx) {
				u.openSubfunction("details", "歷史事件詳情", application.View{}, m.Package, b, fmt.Sprintf("裝置 %s／使用者 %d · %s · %s／%s", p.Device, p.User, m.At.Local().Format("2006-01-02 15:04:05"), m.Source, m.Kind), m.Detail)
				return true
			}
		}
	}
	if p := u.snapshot.EventPage; p != nil {
		for _, e := range p.Events {
			if b := u.eventButtons[e.ID]; b != nil && b.Clicked(gtx) {
				u.openSubfunction("details", "稽核事件詳情", application.View{}, e.Package, b, fmt.Sprintf("裝置：%s\nAndroid 使用者：%d\n連線工作階段：%s\n種類：%s\n結果：%s\n完整原因／決策證據：\n%s", e.Device, e.User, e.Session, e.Kind, e.Result, e.Detail))
				return true
			}
		}
	}
	return false
}
