package ui

import (
	"fmt"
	giokey "gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"sort"
	"strconv"
)

func (u *Window) button(b *widget.Clickable, label string) layout.Widget {
	return u.shortButton(b, label, false)
}
func (u *Window) check(b *widget.Bool, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return material.CheckBox(u.theme, b, label).Layout(gtx) }
}

func selectedPackages(m map[string]*widget.Bool) []string {
	var out []string
	for p, b := range m {
		if b.Value {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}
func selection(m map[string]*widget.Bool, p string) *widget.Bool {
	if m[p] == nil {
		m[p] = new(widget.Bool)
	}
	return m[p]
}
func (u *Window) updateFeatures(gtx layout.Context) {
	u.updateCatalog(gtx)
	if u.aliasDialog.open {
		return
	}
	if u.configureGitHub.Clicked(gtx) {
		u.showSettings(settingsGitHub)
	}
	if u.githubSave.Clicked(gtx) {
		if u.send(application.Command{Kind: "github-settings", Repo: u.githubRepo.Text(), File: u.githubFile.Text(), Secret: u.githubPAT.Text()}) {
			u.githubPAT.SetText("")
		}
	}
	if u.githubSync.Clicked(gtx) {
		if u.githubRepo.Text() != u.snapshot.Settings.GitHubRepo || u.githubFile.Text() != u.snapshot.Settings.GitHubFile || u.githubPAT.Text() != "" {
			u.localMessage = "請先保存 GitHub 設定；同步只使用已保存的儲存庫、檔案及 PAT。"
		} else if u.send(application.Command{Kind: "prepare-github-sync"}) {
			u.confirmationReturn = &u.githubSync
		}
	}
	v := u.current()
	u.updateControlList(gtx)
	if u.traceScopeToggle.Clicked(gtx) && u.activeTab == "" {
		u.traceScopeOpen = !u.traceScopeOpen
		if u.traceScopeOpen {
			u.beginPopup(&u.traceScopeToggle)
			return
		}
	}
	for i := range u.traceTabs {
		if u.traceTabs[i].Clicked(gtx) && u.traceTab != i {
			if u.traceTab == 0 {
				u.traceLivePosition = u.traceTable.Vertical
			} else {
				u.traceHistoryPosition = u.traceTable.Vertical
			}
			u.traceTab = i
			if i == 0 {
				u.traceTable.Vertical = u.traceLivePosition
			} else {
				u.traceTable.Vertical = u.traceHistoryPosition
				u.queryTraceHistory(false)
			}
		}
	}
	for i, hours := range []string{"1", "6", "24", "168"} {
		if u.traceTimePresets[i].Clicked(gtx) {
			u.traceHours.SetText(hours)
		}
	}
	for _, s := range u.snapshot.Features.Scopes {
		key := application.TraceHistoryKey(s.Device, s.User)
		if b := u.traceScopeButtons[key]; b != nil && b.Clicked(gtx) && u.activeTab == "" {
			u.traceScope = key
			u.traceScopeOpen = false
			u.queryTraceHistory(false)
		}
	}
	if u.traceCurrent.Clicked(gtx) {
		u.traceScope = ""
		u.traceScopeOpen = false
		u.queryTraceHistory(false)
	}
	if u.traceStart.Clicked(gtx) && u.activeTab != "" {
		if !traceActive(u.snapshot.Features.Traces[v.Serial]) && u.send(application.Command{Kind: "prepare-trace", Serial: v.Serial, All: u.traceAll.Value, Packages: selectedPackages(u.traceSelected)}) {
			u.confirmationReturn = &u.traceStart
		}
	}
	if u.traceStop.Clicked(gtx) && u.activeTab != "" {
		u.send(application.Command{Kind: "stop-trace", Serial: v.Serial})
	}
	if u.traceHistory.Clicked(gtx) {
		u.queryTraceHistory(false)
	}
	if u.traceNext.Clicked(gtx) {
		u.queryTraceHistory(true)
	}
	for p, b := range u.traceLinks {
		if b.Clicked(gtx) {
			if traceActive(u.snapshot.Features.Traces[v.Serial]) {
				u.localMessage = "目前追蹤來源未變更；請先停止，再重新選擇來源並確認。"
			} else {
				u.traceAll.Value = false
				u.traceSelected = map[string]*widget.Bool{p: {Value: true}}
			}
			u.traceTab = 0
			u.navigate(externalPage)
		}
	}
	for key, b := range u.traceDetails {
		if b.Clicked(gtx) {
			for _, ev := range u.externalView(v).Events {
				if traceEventKey(ev) == key {
					e := ev
					e.Candidates = append([]string(nil), ev.Candidates...)
					u.traceDetail, u.traceDetailReturn = &e, b
					u.traceDetailFocusPending = true
					u.modalReturnFocus = nil
					u.traceReveal.Value = false
					u.traceDetailList.Axis = layout.Vertical
					u.traceDetailList.Position = layout.Position{}
					gtx.Execute(giokey.FocusCmd{Tag: &u.traceDetailClose})
					break
				}
			}
		}
	}
	for _, a := range []struct {
		b    *widget.Clickable
		kind string
	}{{&u.appDisable, "prepare-app-disable"}, {&u.appRestore, "prepare-app-enable"}} {
		if a.b.Clicked(gtx) {
			if u.send(application.Command{Kind: a.kind, Serial: v.Serial, Packages: selectedPackages(u.controlSelected)}) {
				u.confirmationReturn = a.b
			}
		}
	}
}
func (u *Window) controlRows(v application.View) []layout.Widget {
	return []layout.Widget{
		u.note("清單依裝置及 Android 使用者保存；編輯清單不會停用或啟用，每次執行仍須確認。"),
		u.actionBar("batch-members", []barAction{{button: &u.pickerControl, icon: iconAdd, label: "編輯 App 清單"}}, []barAction{{button: &u.controlAll, icon: iconDone, label: "全選"}, {button: &u.controlNone, icon: iconBack, label: "取消全選"}, {button: &u.controlRemove, icon: iconDelete, label: "移除勾選"}}),
		u.note(fmt.Sprintf("執行勾選項目 · 已選 %d 個", len(selectedPackages(u.controlSelected)))), u.actions(u.safety(&u.appDisable, iconStop, "停用勾選 App", "核對後逐項停用"), u.button(&u.appRestore, "啟用勾選 App")),
		u.note("啟用優先恢復本工具保存的原值；外部停用項目經確認才明確啟用。未知結果停止後續，不重送；無須 RAM 監測。"),
	}
}
func (u *Window) queryTraceHistory(next bool) {
	hours, e := strconv.Atoi(u.traceHours.Text())
	if e != nil || hours < 1 || hours > 8760 {
		u.localMessage = "請填入有效歷史小時數"
		return
	}
	v := u.current()
	c := application.Command{Kind: "trace-history", Serial: v.Serial, Hours: hours, Text: u.traceQuery.Text(), All: u.traceHistoryAll.Value, Packages: selectedPackages(u.traceHistorySelected)}
	key := application.TraceHistoryKey(v.Identity.ID, v.Identity.User)
	if u.activeTab == "" {
		c.Serial = ""
		key = application.TraceHistoryKey("", 0)
	}
	if u.activeTab == "" && u.traceScope != "" {
		c.Serial = ""
		key = u.traceScope
		for _, s := range u.snapshot.Features.Scopes {
			if application.TraceHistoryKey(s.Device, s.User) == key {
				c.Device, c.User = s.Device, s.User
			}
		}
		if c.Device == "" {
			u.localMessage = "所選裝置歷史範圍已失效，請重新選擇；未改查其他裝置"
			return
		}
	}
	if next {
		c.RequestID = fmt.Sprint(u.snapshot.Features.Traces[key].Before)
	}
	u.send(c)
}
