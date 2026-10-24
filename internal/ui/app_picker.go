package ui

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/bestpika/go-adb-ui/internal/adb"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
)

const (
	pickComparison   = 2
	pickRule         = 3
	pickGame         = 4
	pickTracking     = 20
	pickTrace        = 21
	pickControl      = 22
	pickTraceHistory = 23
	pickAudit        = 24
)

type appPickerDraft struct {
	owner                      *deviceUI
	connection                 string
	selected                   map[string]*widget.Bool
	candidates                 []string
	limit                      int
	confirm, advanced, add     widget.Clickable
	manual                     widget.Editor
	advancedOpen, focusPending bool
	selectedList               widget.List
	returnTo                   *widget.Clickable
	message                    string
	gesture                    doubleConfirm
}

func (u *Window) openAppPicker(target int, trigger *widget.Clickable) {
	v := u.current()
	u.picker = appPickerDraft{owner: u.deviceUI, connection: v.Connection, selected: map[string]*widget.Bool{}, limit: 1, returnTo: trigger, focusPending: true}
	u.picker.manual.SingleLine = true
	u.picker.selectedList.Axis = layout.Vertical
	var initial []string
	switch target {
	case pickComparison:
		initial, u.picker.limit = comparisonPackages(u.historyPackages.Text()), 8
	case pickRule:
		initial = comparisonPackages(u.rulePackage.Text())
	case pickGame:
		initial = comparisonPackages(u.gamePackage.Text())
	case pickTracking:
		initial = comparisonPackages(u.packageEditor.Text())
	case pickAudit:
		initial = comparisonPackages(u.eventPackage.Text())
	case pickTrace:
		initial, u.picker.limit = selectedPackages(u.traceSelected), 10000
	case pickTraceHistory:
		initial, u.picker.limit = selectedPackages(u.traceHistorySelected), 10000
	case pickControl:
		initial, u.picker.limit = slices.Clone(u.controlMembers(v)), 128
	}
	for _, p := range v.Installed {
		if target == pickControl && device.AppControlCritical(p.Package) {
			continue
		}
		u.picker.candidates = append(u.picker.candidates, p.Package)
	}
	// Saved/uninstalled packages remain selectable for offline queries. Control
	// operations, however, must never grow beyond their installed candidate set.
	for _, pkg := range initial {
		u.picker.selected[pkg] = &widget.Bool{Value: true}
		if !slices.Contains(u.picker.candidates, pkg) {
			u.picker.candidates = append(u.picker.candidates, pkg)
		}
	}
	u.pickerOpen, u.pickerTarget = true, target
	u.modalReturnFocus = nil
	u.pickerSearch.SetText("")
	u.pickerList.Position = layout.Position{}
	u.installedUnit.open = false
}

func (u *Window) updatePickerTriggers(gtx layout.Context) bool {
	if u.appPicker.Clicked(gtx) {
		u.openAppPicker(u.page, &u.appPicker)
		return true
	}
	for _, item := range []struct {
		b      *widget.Clickable
		target int
	}{
		{&u.pickerTracking, pickTracking}, {&u.pickerAudit, pickAudit}, {&u.pickerTrace, pickTrace}, {&u.pickerControl, pickControl}, {&u.pickerTraceHistory, pickTraceHistory},
	} {
		if item.b.Clicked(gtx) {
			if item.target == pickTrace && traceActive(u.snapshot.Features.Traces[u.current().Serial]) {
				return true
			}
			u.openAppPicker(item.target, item.b)
			return true
		}
	}
	return false
}

func (u *Window) closeAppPicker(gtx layout.Context, apply bool) {
	if apply && u.picker.owner == u.deviceUI {
		pkgs := selectedPackages(u.picker.selected)
		if len(pkgs) > u.picker.limit {
			u.picker.message = fmt.Sprintf("最多選擇 %d 個 App", u.picker.limit)
			return
		}
		value := strings.Join(pkgs, ", ")
		switch u.pickerTarget {
		case pickComparison:
			u.historyPackages.SetText(value)
		case pickRule:
			u.rulePackage.SetText(value)
		case pickGame:
			u.gamePackage.SetText(value)
		case pickTracking:
			u.packageEditor.SetText(value)
		case pickAudit:
			u.eventPackage.SetText(value)
		case pickTrace:
			u.traceSelected = cloneSelection(pkgs)
		case pickTraceHistory:
			u.traceHistorySelected = cloneSelection(pkgs)
		case pickControl:
			if u.current().Connection != u.picker.connection || !u.send(application.Command{Kind: "control-list", Serial: u.current().Serial, Text: u.picker.connection, Packages: pkgs}) {
				return
			}
			u.controlSelected = cloneSelection(pkgs)
		}
	}
	u.pickerOpen = false
	u.modalReturnFocus = u.picker.returnTo
	if u.picker.returnTo != nil {
		gtx.Execute(key.FocusCmd{Tag: u.picker.returnTo})
	}
	gtx.Execute(op.InvalidateCmd{})
}

func cloneSelection(pkgs []string) map[string]*widget.Bool {
	m := map[string]*widget.Bool{}
	for _, p := range pkgs {
		m[p] = &widget.Bool{Value: true}
	}
	return m
}

func (u *Window) updateAppPicker(gtx layout.Context) {
	if u.picker.owner != u.deviceUI || u.picker.connection != u.current().Connection {
		u.closeAppPicker(gtx, false)
		return
	}
	for u.modalOutside.Clicked(gtx) {
	}
	for u.modalSurface.Clicked(gtx) {
	}
	for pkg, b := range u.picker.selected {
		if b.Update(gtx) && b.Value {
			if u.picker.limit == 1 {
				for other, value := range u.picker.selected {
					if other != pkg {
						value.Value = false
					}
				}
			} else if len(selectedPackages(u.picker.selected)) > u.picker.limit {
				b.Value = false
				u.picker.message = fmt.Sprintf("最多選擇 %d 個 App，請先移除其他項目", u.picker.limit)
			}
		}
	}
	if u.picker.advanced.Clicked(gtx) {
		u.picker.advancedOpen = !u.picker.advancedOpen
	}
	if u.picker.add.Clicked(gtx) {
		pkgs := comparisonPackages(u.picker.manual.Text())
		current := selectedPackages(u.picker.selected)
		if u.picker.limit == 1 {
			current = nil
		}
		valid := true
		for _, pkg := range pkgs {
			if !adb.Package(pkg) && pkg != "android" {
				valid = false
				break
			}
			if !slices.Contains(current, pkg) {
				current = append(current, pkg)
			}
		}
		if !valid || len(current) > u.picker.limit {
			u.picker.message = fmt.Sprintf("請輸入有效套件名稱，最多 %d 個 App", u.picker.limit)
		} else {
			u.picker.selected = cloneSelection(current)
			for _, pkg := range current {
				if !slices.Contains(u.picker.candidates, pkg) {
					u.picker.candidates = append(u.picker.candidates, pkg)
				}
			}
			u.picker.manual.SetText("")
			u.picker.message = ""
		}
	}
	if u.pickerClose.Clicked(gtx) {
		u.closeAppPicker(gtx, false)
		return
	}
	u.picker.gesture.observe(fmt.Sprint(u.pickerTarget, u.picker.connection, selectedPackages(u.picker.selected)))
	if u.picker.confirm.Clicked(gtx) {
		if u.picker.gesture.accept(gtx.Now, fmt.Sprint(u.pickerTarget, u.picker.connection, selectedPackages(u.picker.selected))) {
			u.closeAppPicker(gtx, true)
		}
	}
}

func (u *Window) pickerGroups() (chosen, available []string) {
	v := u.current()
	query := strings.ToLower(strings.TrimSpace(u.pickerSearch.Text()))
	for _, pkg := range u.picker.candidates {
		if selection(u.picker.selected, pkg).Value {
			chosen = append(chosen, pkg)
		} else if query == "" || strings.Contains(strings.ToLower(pkg+" "+u.nameChoice(v, pkg).Text+storeSearchAlias(pkg)), query) {
			available = append(available, pkg)
		}
	}
	less := func(a, b string) int {
		x, y := strings.ToLower(u.nameChoice(v, a).Text), strings.ToLower(u.nameChoice(v, b).Text)
		if c := strings.Compare(x, y); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	}
	slices.SortFunc(chosen, less)
	slices.SortFunc(available, less)
	return
}

func (u *Window) pickerPanel(gtx layout.Context) layout.Dimensions {
	if u.picker.focusPending {
		if gtx.Source.Focused(&u.pickerSearch) {
			u.picker.focusPending = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &u.pickerSearch})
		}
	}
	chosen, available := u.pickerGroups()
	header := u.stack(u.heading("選擇 App"), u.editor(&u.pickerSearch, "搜尋未選 App", "App 名稱或套件；已選項目不會隱藏"))
	body := func(gtx layout.Context) layout.Dimensions {
		availableGroup := func(gtx layout.Context) layout.Dimensions {
			extra := []layout.Widget{}
			if u.pickerTarget != pickControl {
				extra = append(extra, u.disclosureButton(&u.picker.advanced, u.picker.advancedOpen, "進階：輸入套件名稱"))
				if u.picker.advancedOpen {
					extra = append(extra, u.fields(u.editor(&u.picker.manual, "完整套件；多選以逗號分隔", "可填已解除安裝的套件"), u.button(&u.picker.add, "加入草稿")))
				}
			}
			return u.pickerGroup(gtx, &u.pickerList, fmt.Sprintf("可加入 App · %d 個符合", len(available)), available, extra...)
		}
		selectedGroup := func(gtx layout.Context) layout.Dimensions {
			return u.pickerGroup(gtx, &u.picker.selectedList, fmt.Sprintf("已選 %d 個 App", len(chosen)), chosen)
		}
		if gtx.Constraints.Max.X >= gtx.Dp(700) {
			return layout.Flex{}.Layout(gtx, layout.Flexed(1, availableGroup), layout.Rigid(layout.Spacer{Width: 20}.Layout), layout.Flexed(1, selectedGroup))
		}
		selectedHeight := gtx.Constraints.Max.Y / 3
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(chosen) == 0 {
					return u.note("已選 0 個 App")(gtx)
				}
				gtx.Constraints.Min.Y = 0
				gtx.Constraints.Max.Y = selectedHeight
				return u.pickerGroup(gtx, &u.picker.selectedList, fmt.Sprintf("已選 %d 個 App", len(chosen)), chosen)
			}),
			layout.Flexed(1, availableGroup))
	}
	footer := []layout.Widget{}
	if u.picker.message != "" {
		footer = append(footer, u.note(u.picker.message))
	}
	footer = append(footer, u.actions(u.iconAction(&u.pickerClose, iconBack, "取消", "取消；Esc 不套用草稿", false, false), u.bounded(190, u.button(&u.picker.confirm, u.picker.gesture.label(gtx)))))
	return u.dialogFrame(gtx, header, body, u.stack(footer...))
}

func (u *Window) pickerGroup(gtx layout.Context, list *widget.List, title string, packages []string, extra ...layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(u.note(title)), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		if len(packages) == 0 {
			extra = append([]layout.Widget{u.note("沒有符合的 App；可更新清單或調整搜尋，不需要開始 RAM 監測。")}, extra...)
		}
		return material.List(u.theme, list).Layout(gtx, len(packages)+len(extra), func(gtx layout.Context, i int) layout.Dimensions {
			if i >= len(packages) {
				return layout.Inset{Top: 4, Bottom: 4, Right: 12}.Layout(gtx, extra[i-len(packages)])
			}
			pkg := packages[i]
			label := statusParts(u.nameChoice(u.current(), pkg).Text, pkg, appClassification(u.current(), pkg))
			return layout.Inset{Top: 4, Bottom: 4, Right: 12}.Layout(gtx, u.visibleName(u.current(), pkg, u.check(selection(u.picker.selected, pkg), label)))
		})
	}))
}

func packageSummary(pkgs []string) string {
	if len(pkgs) == 0 {
		return "尚未選擇 App"
	}
	text := strings.Join(pkgs[:min(3, len(pkgs))], "、")
	if len(pkgs) > 3 {
		text += "…"
	}
	return fmt.Sprintf("已選 %d 個 App · %s", len(pkgs), text)
}

func (u *Window) appSelectionField(trigger *widget.Clickable, packages []string) layout.Widget {
	return u.fields(u.note(packageSummary(packages)), u.iconAction(trigger, iconSearch, "選擇 App", "開啟 App 選取視窗；確認只填欄位", false, false))
}
