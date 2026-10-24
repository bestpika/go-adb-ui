package ui

import (
	"crypto/sha256"
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/external"
)

func traceActive(t application.TraceView) bool {
	return t.Status == "starting" || t.Status == "running"
}

func traceEventKey(e external.Event) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%+v", e))))
}

func (u *Window) externalView(v application.View) application.TraceView {
	if u.activeTab != "" && u.traceTab == 0 {
		return u.snapshot.Features.Traces[v.Serial]
	}
	k := u.traceScope
	if k == "" {
		if u.activeTab == "" {
			k = application.TraceHistoryKey("", 0)
		} else {
			k = application.TraceHistoryKey(v.Identity.ID, v.Identity.User)
		}
	}
	return u.snapshot.Features.Traces[k]
}

func (u *Window) externalHeader(v application.View) layout.Widget {
	if u.activeTab == "" {
		return u.fields(u.singleLine("所有裝置的外部開啟紀錄", 24), u.help("external-history", "此頁只查詢本機已保存歷史，不連接手機、不啟動追蹤。追蹤功能只在各裝置標籤中提供；紀錄不代表實際啟動成功。"))
	}
	t := u.snapshot.Features.Traces[v.Serial]
	status := statusParts(statusLabel(t.Status), t.Detail)
	if t.Status == "" {
		status = "尚未開始追蹤；與 RAM 監測分開，不會自動啟動。"
	}
	source := "尚無生效來源"
	if t.Status != "" {
		source = "本次追蹤來源：" + packageSummary(t.Packages)
		if t.All {
			source = "本次追蹤來源：所有 App"
		}
	}
	return u.stack(
		u.fields(u.pageTitle(), u.help("external-records", "僅記錄確認後的新啟動請求，不代表啟動成功。Android 可能隱藏網址；WebView、代理與後續跳轉未必可見。來源以系統 UID 核對，不按時間猜測。本機歷史可與追蹤並行，不會讀手機或改變追蹤來源。")),
		u.note(statusParts(status, source)),
		u.actions(func(gtx layout.Context) layout.Dimensions {
			if traceActive(t) || v.Serial == "" || !v.Opened {
				gtx = gtx.Disabled()
			}
			return u.iconAction(&u.traceStart, iconObserve, "開始追蹤", "開始追蹤", true, false)(gtx)
		}, func(gtx layout.Context) layout.Dimensions {
			if !traceActive(t) {
				gtx = gtx.Disabled()
			}
			return u.button(&u.traceStop, "停止追蹤")(gtx)
		}, u.tabChoice(&u.traceTabs[0], "目前追蹤", u.traceTab == 0), u.tabChoice(&u.traceTabs[1], "本機歷史", u.traceTab == 1)))
}

func (u *Window) externalContent(gtx layout.Context) layout.Dimensions {
	v := u.current()
	if u.activeTab == "" {
		v = application.View{}
	}
	header := append([]layout.Widget{u.externalHeader(v)}, u.externalRows(v)...)
	t := u.externalView(v)
	columns := []desktopColumn{{minWidth: 170}, {minWidth: 170}, {minWidth: 210, weight: 1}, {minWidth: 210, weight: 1}, {minWidth: 230, weight: 2}, {minWidth: 90}}
	return u.desktopContent(gtx, header, &u.traceTable, len(t.Events), columns, func(gtx layout.Context, row, col int) layout.Dimensions {
		if row < 0 {
			return u.text([]string{"手機時間", "裝置／使用者", "來源 App", "目標 App", "網址，已遮蔽", "操作"}[col])(gtx)
		}
		e := t.Events[row]
		source, target := traceEndpoints(e)
		switch col {
		case 0:
			return u.note(e.At.Local().Format("01-02 15:04:05"))(gtx)
		case 1:
			dev, user := e.RecordDevice, e.RecordUser
			if dev == "" {
				dev, user = v.Identity.ID, v.Identity.User
			}
			return u.stack(u.singleLine(dev, 14), u.note(fmt.Sprintf("使用者 %d", user)))(gtx)
		case 2:
			if e.SourcePackage != "" {
				if u.nameChoice(v, e.SourcePackage).Text == e.SourcePackage {
					return u.singleLine(e.SourcePackage, 16)(gtx)
				}
				return u.stack(u.singleLine(u.nameChoice(v, e.SourcePackage).Text, 16), u.singleLine(e.SourcePackage, 14))(gtx)
			}
			return u.note(source)(gtx)
		case 3:
			if e.TargetPackage != "" {
				if u.nameChoice(v, e.TargetPackage).Text == e.TargetPackage {
					return u.singleLine(e.TargetPackage, 16)(gtx)
				}
				return u.stack(u.singleLine(u.nameChoice(v, e.TargetPackage).Text, 16), u.singleLine(e.TargetPackage, 14))(gtx)
			}
			return u.note(target)(gtx)
		case 4:
			return u.singleLine(external.MaskURI(e.URI), 14)(gtx)
		default:
			return u.shortButton(u.traceDetails[traceEventKey(e)], "詳情", false)(gtx)
		}
	})
}

func (u *Window) externalRows(v application.View) []layout.Widget {
	t := u.externalView(v)
	var rows []layout.Widget
	if u.localMessage != "" {
		rows = append(rows, u.text(u.localMessage))
	}
	if u.snapshot.Message != "" {
		rows = append(rows, u.note(u.snapshot.Message))
	}
	if u.snapshot.DatabaseError != "" {
		rows = append(rows, u.text(u.snapshot.DatabaseError))
	}
	if u.activeTab != "" && u.traceTab == 0 {
		active := traceActive(t)
		if active {
			rows = append(rows, u.note("變更來源須先停止再確認；清單網址遮蔽，詳情可個別揭露。"))
		} else {
			rows = append(rows, u.actions(u.check(&u.traceAll, "所有 App，限目前裝置與 Android 使用者"), func(gtx layout.Context) layout.Dimensions {
				if u.traceAll.Value {
					gtx = gtx.Disabled()
				}
				return u.iconAction(&u.pickerTrace, iconSearch, "選擇來源 App", "選擇來源 App；確認只填欄位", false, false)(gtx)
			}))
			if !u.traceAll.Value {
				rows = append(rows, u.note(packageSummary(selectedPackages(u.traceSelected))))
			}
			rows = append(rows, u.note("網址只保存在本機；清單一律遮蔽，詳情可個別揭露。"))
		}
	} else {
		var scopeField layout.Widget
		if u.activeTab == "" {
			scopeField = u.traceScopeField
		} else {
			scopeField = u.note(fmt.Sprintf("僅此裝置 %s · 使用者 %d", v.Identity.ID, v.Identity.User))
		}
		sources := u.actions(u.check(&u.traceHistoryAll, "查詢所有來源 App"), func(gtx layout.Context) layout.Dimensions {
			if u.traceHistoryAll.Value {
				gtx = gtx.Disabled()
			}
			return u.iconAction(&u.pickerTraceHistory, iconSearch, "選擇來源 App", "選擇歷史來源；確認只填欄位", false, false)(gtx)
		})
		rows = append(rows, u.actions(u.bounded(360, scopeField), sources), u.fieldToolbar(u.historyHoursField(), u.toolbarItem("", 0, u.tabChoice(&u.traceTimePresets[0], "1 小時", u.traceHours.Text() == "1")), u.toolbarItem("", 0, u.tabChoice(&u.traceTimePresets[1], "6 小時", u.traceHours.Text() == "6")), u.toolbarItem("", 0, u.tabChoice(&u.traceTimePresets[2], "24 小時", u.traceHours.Text() == "24")), u.toolbarItem("", 0, u.tabChoice(&u.traceTimePresets[3], "7 天", u.traceHours.Text() == "168")), u.toolbarEditor(&u.traceQuery, "搜尋來源、網址或目標", "套件、網域或頁面", 300), u.toolbarItem("", 0, u.button(&u.traceHistory, "查詢本機歷史"))))
		if !u.traceHistoryAll.Value {
			rows = append(rows, u.note(packageSummary(selectedPackages(u.traceHistorySelected))))
		}
		if msg := statusParts(statusLabel(t.Status), t.Detail); msg != "" {
			rows = append(rows, u.note(msg))
		}
	}
	keys := make([]string, 0, len(t.Events))
	keep := map[string]bool{}
	for _, e := range t.Events {
		k := traceEventKey(e)
		keys = append(keys, k)
		keep[k] = true
		if u.traceDetails[k] == nil {
			u.traceDetails[k] = new(widget.Clickable)
		}
	}
	for k := range u.traceDetails {
		if !keep[k] {
			delete(u.traceDetails, k)
		}
	}
	if u.activeTab != "" && u.traceTab == 0 {
		if len(u.traceRenderedKeys) > 0 && u.traceTable.Vertical.First > 0 {
			if delta := slices.Index(keys, u.traceRenderedKeys[0]); delta > 0 {
				u.traceTable.Vertical.First += delta
			}
		}
		u.traceRenderedKeys = keys
	}
	if len(t.Events) == 0 {
		empty := "尚未開始追蹤；開始後先建立基準，不回抓既有紀錄。"
		switch t.Status {
		case "starting":
			empty = "正在建立基準，請稍候；既有 logcat 不存入歷史。"
		case "running":
			empty = "尚未觀察到新啟動請求，不代表 App 沒有開啟網址。"
		case "failed":
			empty = "本次作業失敗，請查看上方原因；不是查無紀錄。"
		case "loading":
			empty = "正在查詢本機歷史…"
		case "history":
			empty = "此查詢範圍沒有符合的已保存紀錄。"
		case "stopped":
			empty = "追蹤已停止，本次尚無紀錄；可切換本機歷史查詢。"
		default:
			if u.activeTab == "" || u.traceTab == 1 {
				empty = "尚未查詢本機歷史，請選擇範圍及條件。"
			}
		}
		rows = append(rows, u.note(empty))
	}
	return rows
}

func traceEndpoints(e external.Event) (source, target string) {
	source = e.SourcePackage
	if source == "" {
		source = fmt.Sprintf("UID %d · 來源未確認", e.SourceUID)
	}
	target = e.Component
	if target == "" {
		target = e.TargetPackage
	}
	if target == "" {
		target = "目標未記錄"
	}
	return
}

func (u *Window) traceScopeField(gtx layout.Context) layout.Dimensions {
	label := "所有裝置與使用者"
	for _, s := range u.snapshot.Features.Scopes {
		if application.TraceHistoryKey(s.Device, s.User) == u.traceScope {
			label = fmt.Sprintf("%s · 使用者 %d", s.Device, s.User)
		}
	}
	d := u.button(&u.traceScopeToggle, "範圍："+label+" ▾")(gtx)
	u.recordPopupAnchor(&u.traceScopeToggle, image.Rectangle{Max: d.Size})
	return d
}

func (u *Window) closeTraceDetail(gtx layout.Context) {
	u.traceDetail = nil
	u.traceReveal.Value = false
	u.modalReturnFocus = u.traceDetailReturn
	if u.traceDetailReturn != nil {
		gtx.Execute(key.FocusCmd{Tag: u.traceDetailReturn})
	}
	gtx.Execute(op.InvalidateCmd{})
}

func (u *Window) traceDetailPanel(gtx layout.Context) layout.Dimensions {
	if u.traceDetailFocusPending {
		if gtx.Source.Focused(&u.traceDetailClose) {
			u.traceDetailFocusPending = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &u.traceDetailClose})
		}
	}
	e := u.traceDetail
	source, target := traceEndpoints(*e)
	uri := external.MaskURI(e.URI)
	if u.traceReveal.Value {
		uri = e.URI
	}
	rows := []layout.Widget{u.text(source + " → " + target), u.note("僅為啟動請求，結果未確認；不會自動開啟網址。"), u.text("手機時間：" + e.At.Local().Format("2006-01-02 15:04:05.000")), u.text("本機接收：" + e.Received.Local().Format("2006-01-02 15:04:05.000")), u.text(fmt.Sprintf("來源 UID：%d · %s\n候選：%s\n目標使用者：%d\n動作：%s\n系統記錄 PID：%d", e.SourceUID, statusLabel(e.SourceQuality), strings.Join(e.Candidates, ", "), e.TargetUser, e.Action, e.LoggerPID)), u.check(&u.traceReveal, "顯示本筆網址原文，可能含敏感內容"), u.text(uri)}
	if e.Truncated {
		rows = append(rows, u.note("網址已由系統截斷，無法還原。"))
	}
	if e.RecordDevice != "" {
		rows = append([]layout.Widget{u.text(fmt.Sprintf("紀錄所屬裝置：%s · Android 使用者 %d", e.RecordDevice, e.RecordUser))}, rows...)
	}
	return u.dialogFrame(gtx, u.heading("外部開啟紀錄詳情"), func(gtx layout.Context) layout.Dimensions {
		return material.List(u.theme, &u.traceDetailList).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Bottom: 12, Right: 12}.Layout(gtx, rows[i])
		})
	}, u.iconAction(&u.traceDetailClose, iconBack, "關閉", "關閉詳情；Esc 亦可關閉", false, false))
}
