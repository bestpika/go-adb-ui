package ui

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"image"
	"image/color"
)

func (u *Window) normalBody(gtx layout.Context) layout.Dimensions {
	compact := gtx.Constraints.Max.X < gtx.Dp(1000)
	if compact && u.menuOpen {
		return u.navigation(gtx)
	}
	if u.devicesOpen {
		return u.content(gtx, u.deviceSelectorRows())
	}
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if compact {
				return layout.Dimensions{}
			}
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(212), gtx.Dp(212)
			return u.navigation(gtx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			u.pageOrigin = image.Pt(0, gtx.Dp(44))
			if !compact {
				u.pageOrigin.X = gtx.Dp(212)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(44)), min(gtx.Constraints.Max.Y, gtx.Dp(44))
					return u.tabNavigation(gtx)
				}),
				layout.Flexed(1, u.pageContent))
		}))
}

func (u *Window) pageContent(gtx layout.Context) layout.Dimensions {
	if u.page == appsPage && !u.snapshot.Rebuilding && !u.snapshot.RestartRequired && u.snapshot.DatabaseError == "" {
		return u.installedContent(gtx)
	}
	if u.page == storePage && !u.snapshot.Rebuilding && !u.snapshot.RestartRequired && u.snapshot.DatabaseError == "" {
		return u.controlContent(gtx)
	}
	if u.page == catalogPage && !u.snapshot.Rebuilding && !u.snapshot.RestartRequired && u.snapshot.DatabaseError == "" {
		return u.catalogContent(gtx)
	}
	if u.page == externalPage && !u.snapshot.Rebuilding && !u.snapshot.RestartRequired && u.snapshot.DatabaseError == "" {
		return u.externalContent(gtx)
	}
	return u.content(gtx, u.ordinaryRows())

}
func (u *Window) contentLayers(gtx layout.Context) layout.Dimensions {
	if u.snapshot.Closing != nil {
		return u.confirmationOverlay(gtx, u.closingPanel)
	}
	if u.confirmationKey() != "" {
		return u.confirmationOverlay(gtx, u.confirmationPanel)
	}
	if u.importExpanded {
		return u.confirmationOverlay(gtx, u.nameImportPanel)
	}
	if u.subfunction != nil {
		return u.confirmationOverlay(gtx, u.subfunctionPanel)
	}
	if u.actionMenu != nil {
		return u.popupOverlay(gtx, 320, u.actionMenuPanel)
	}
	if u.helpText != "" {
		return u.modalOverlay(gtx, &u.helpOutside, &u.helpSurface, u.helpPanel)
	}
	if u.pickerOpen {
		return u.confirmationOverlay(gtx, u.pickerPanel)
	}
	if u.aliasDialog.open {
		return u.confirmationOverlay(gtx, u.aliasDialogPanel)
	}
	if u.traceDetail != nil {
		return u.confirmationOverlay(gtx, u.traceDetailPanel)
	}
	if u.appDialog.open {
		if u.appDialog.menu {
			return u.popupOverlay(gtx, 310, u.appMenuPanel)
		}
		return u.confirmationOverlay(gtx, u.appDialogPanel)
	}
	if u.installedUnit.open {
		return u.popupOverlay(gtx, 140, u.unitMenuPanel)
	}
	if u.traceScopeOpen {
		return u.popupOverlay(gtx, 520, u.scopeMenuPanel)
	}
	d := u.normalBody(gtx)
	if b := u.modalReturnFocus; b != nil {
		if gtx.Source.Focused(b) {
			u.modalReturnFocus = nil
		} else {
			gtx.Execute(key.FocusCmd{Tag: b})
		}
	}
	return d
}
func (u *Window) confirmationOverlay(gtx layout.Context, panel layout.Widget) layout.Dimensions {
	return u.modalOverlay(gtx, &u.modalOutside, &u.modalSurface, panel)
}

// Discard already queued background intents as well as blocking pointer input.
// Otherwise a click queued just before opening a dialog could run after cancel.
func (u *Window) discardModalBackground(gtx layout.Context) {
	for _, b := range u.importDevices {
		if u.importExpanded && u.confirmationKey() == "" && !u.importWaiting {
			continue
		}
		for b.Clicked(gtx) {
		}
	}
	for _, b := range []*widget.Clickable{
		&u.scan, &u.connect, &u.saveADB, &u.playConsent, &u.clearPlay, &u.autoPlay, &u.saveTuning,
		&u.saveEndpoint, &u.pickADB, &u.refreshDiagnostic, &u.reclaimDatabase, &u.cancelReclaim,
		&u.menuButton, &u.deviceMenu, &u.downloadADB, &u.toolDownloadCancel, &u.checkADB,
		&u.importOpen, &u.importBrowse, &u.importLocal, &u.importDevice,
		&u.configureTools, &u.saveToolsRoot, &u.pickToolsRoot, &u.discover, &u.cancelDiscover,
		&u.configureGitHub, &u.githubSave, &u.githubSync, &u.catalogSave, &u.catalogAdd, &u.rebuildDatabase, &u.wirelessPrepare,
		&u.appDisable, &u.appRestore, &u.traceStart, &u.traceStop, &u.traceHistory, &u.traceNext, &u.traceCurrent,
		&u.monitorCurrent, &u.rankingRefresh, &u.installedRefresh, &u.installedCancel, &u.reopenDevice, &u.retryClose,
		&u.appPicker, &u.pickerTracking, &u.pickerAudit, &u.pickerTrace, &u.pickerTraceHistory, &u.pickerControl,
		&u.newTab, &u.homeButton, &u.addDevice, &u.track, &u.protect, &u.history, &u.events, &u.eventNext,
		&u.lookupName, &u.lookupPlay, &u.saveAlias, &u.prepareStop, &u.gameStart, &u.gameEnd, &u.gameAd,
		&u.gameRestart, &u.rewardOK, &u.rewardFailed, &u.resetReward, &u.gameExits, &u.prepareStore,
		&u.ruleAllow, &u.ruleThreshold, &u.ruleLow, &u.ruleObserve, &u.ruleDisabled, &u.ruleArmed,
		&u.rootMemory, &u.preparation, &u.independentStore, &u.refreshStore,
		&u.installedUnit.toggle, &u.installedUnit.kb, &u.installedUnit.mb,
		&u.appSortName, &u.appSortMemory, &u.appFilterReset, &u.controlRemove, &u.controlAll, &u.controlNone,
		&u.appUnattributed,
		&u.traceScopeToggle,
	} {
		if u.subfunctionAllows(b) || u.actionMenuAllows(b) {
			continue
		}
		if u.importExpanded && u.confirmationKey() == "" && !u.importWaiting && (b == &u.importBrowse || b == &u.importLocal || b == &u.importDevice) {
			continue
		}
		if b == &u.catalogSave && u.aliasDialog.open {
			continue
		}
		if u.installedUnit.open && (b == &u.installedUnit.toggle || b == &u.installedUnit.kb || b == &u.installedUnit.mb) {
			continue
		}
		if u.traceScopeOpen && (b == &u.traceScopeToggle || b == &u.traceCurrent) {
			continue
		}
		for b.Clicked(gtx) {
		}
	}
	for _, buttons := range [][]widget.Clickable{u.nav[:], u.themeChoices[:], u.historyPresets[:], u.ruleTabs[:], u.advanced[:], u.traceTabs[:], u.traceTimePresets[:], u.installedFilters[:]} {
		for i := range buttons {
			for buttons[i].Clicked(gtx) {
			}
		}
	}
	for _, m := range []map[string]*widget.Clickable{
		u.traceScopeButtons, u.traceLinks, u.traceDetails, u.tabButtons, u.closeTabButtons,
		u.deviceButtons, u.monitorButtons, u.forgetButtons, u.restoreButtons, u.exportButtons,
		u.endpointButtons, u.forgetEndpointButtons, u.deviceDetailButtons, u.discoveryButtons, u.catalogEdit, u.helpButtons,
		u.prepButtons, u.historyMarkerButtons, u.rankButtons, u.rankTargetButtons, u.legendButtons, u.copyPackages, u.playLinks,
	} {
		for _, b := range m {
			if u.subfunctionAllows(b) || u.actionMenuAllows(b) {
				continue
			}
			if u.traceScopeOpen {
				if _, ok := u.traceScopeButtons[u.scopeButtonKey(b)]; ok && u.scopeButtonKey(b) != "" {
					continue
				}
			}
			for b.Clicked(gtx) {
			}
		}
	}
	for _, b := range u.eventButtons {
		for b.Clicked(gtx) {
		}
	}
	for _, a := range u.appActions {
		for _, b := range []*widget.Clickable{&a.stop, &a.toggle, &a.more} {
			for b.Clicked(gtx) {
			}
		}
	}
	for _, b := range u.controlSelected {
		value := b.Value
		b.Update(gtx)
		b.Value = value
	}
	for _, b := range []*widget.Bool{&u.traceAll, &u.traceHistoryAll, &u.eventAll, &u.rankByName, &u.runningOnly, &u.memoryOnly} {
		value := b.Value
		b.Update(gtx)
		b.Value = value
	}
}

func (u *Window) modalOverlay(gtx layout.Context, outside, surface *widget.Clickable, panel layout.Widget) layout.Dimensions {
	full := gtx.Constraints.Max
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(u.frozenBody),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(full)
			return outside.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
				paint.Fill(gtx.Ops, color.NRGBA{A: 145})
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(full)
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					maxSize := gtx.Constraints.Max
					preferred := u.dialogSize(gtx)
					maxSize.X = min(maxSize.X, preferred.X)
					maxSize.Y = min(maxSize.Y, preferred.Y)
					gtx.Constraints = layout.Exact(maxSize)
					if u.compactDialog() {
						gtx.Constraints.Min.Y = 0
					}
					return surface.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						defer clip.UniformRRect(image.Rectangle{Max: maxSize}, gtx.Dp(12)).Push(gtx.Ops).Pop()
						return widget.Border{Color: u.colors().border, CornerRadius: unit.Dp(12), Width: unit.Dp(1)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Stack{}.Layout(gtx, layout.Expanded(u.dialogBackground), layout.Stacked(panel))
						})
					})
				})
			})
		}))
}

func (u *Window) dialogBackground(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Min
	size.X = gtx.Constraints.Max.X
	if !u.compactDialog() {
		size.Y = gtx.Constraints.Max.Y
	}
	paint.FillShape(gtx.Ops, u.colors().surface, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(12)).Op(gtx.Ops))
	return layout.Dimensions{Size: size}
}

func (u *Window) dialogSize(gtx layout.Context) image.Point {
	w, h := 880, 600
	switch {
	case u.subfunction != nil:
		w, h = 880, 640
	case u.importExpanded || u.snapshot.Features.Confirmation != nil && u.snapshot.Features.Confirmation.Kind == "name-import":
		w, h = 1200, 800
	case u.pickerOpen:
		w, h = 1200, 800
	case u.helpText != "":
		w, h = 720, 440
	case u.aliasDialog.open:
		w, h = 680, 440
	case u.traceDetail != nil:
		w, h = 840, 600
	case u.appDialog.open:
		w, h = 800, 400
		for _, g := range u.current().AppRanking {
			if g.Package == u.appDialog.pkg {
				h += min(8, len(g.Processes)) * 28
			}
		}
	case u.snapshot.Closing != nil:
		w, h = 800, 440
	}
	return image.Pt(gtx.Dp(unit.Dp(w)), gtx.Dp(unit.Dp(h)))
}

func (u *Window) compactDialog() bool {
	return u.snapshot.Closing == nil && u.confirmationKey() == "" && !u.pickerOpen && u.traceDetail == nil && (u.helpText != "" || u.aliasDialog.open || u.appDialog.open || u.subfunction != nil)
}

func (u *Window) modalOpen() bool {
	return u.subfunction != nil || u.actionMenu != nil || u.importExpanded || u.snapshot.Closing != nil || u.confirmationKey() != "" || u.helpText != "" || u.pickerOpen || u.traceDetail != nil || u.aliasDialog.open || u.appDialog.open || u.installedUnit.open || u.traceScopeOpen
}

func (u *Window) frozenBody(gtx layout.Context) layout.Dimensions {
	previousBackground := u.renderingBackground
	u.renderingBackground = true
	defer func() { u.renderingBackground = previousBackground }()
	gtx.Constraints = layout.Exact(gtx.Constraints.Max)
	position, side, tabs := u.list.Position, u.sideList.Position, u.tabList.Position
	horizontal, vertical := u.catalogTable.Horizontal, u.catalogTable.Vertical
	appH, appV := u.installedTable.Horizontal, u.installedTable.Vertical
	controlH, controlV := u.controlTable.Horizontal, u.controlTable.Vertical
	traceH, traceV := u.traceTable.Horizontal, u.traceTable.Vertical
	toolbar := u.toolbarList.Position
	rendered := u.traceRenderedKeys
	appKeys, appCriteria := u.installedRenderedKeys, u.installedCriteria
	d := u.normalBody(gtx.Disabled())
	u.list.Position, u.sideList.Position, u.tabList.Position = position, side, tabs
	u.traceRenderedKeys = rendered
	u.installedRenderedKeys, u.installedCriteria = appKeys, appCriteria
	u.catalogTable.Horizontal, u.catalogTable.Vertical = horizontal, vertical
	u.installedTable.Horizontal, u.installedTable.Vertical = appH, appV
	u.controlTable.Horizontal, u.controlTable.Vertical = controlH, controlV
	u.traceTable.Horizontal, u.traceTable.Vertical = traceH, traceV
	u.toolbarList.Position = toolbar
	return d
}

// dialogFrame keeps headings and actions outside the independently scrolling body.
func (u *Window) dialogFrame(gtx layout.Context, header, body, footer layout.Widget) layout.Dimensions {
	return layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		headerLimit := gtx.Constraints.Max.Y / 2
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, headerLimit)
				defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
				return layout.Inset{Bottom: 12}.Layout(gtx, header)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if u.compactDialog() {
					gtx.Constraints.Min.Y = 0
				}
				return body(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Inset{Top: 12}.Layout(gtx, footer) }))
	})
}
func (u *Window) closingPanel(gtx layout.Context) layout.Dimensions {
	c := u.snapshot.Closing
	rows := []layout.Widget{u.text(c.Message)}
	return u.dialogFrame(gtx, u.heading("正在安全結束"), func(gtx layout.Context) layout.Dimensions {
		return material.List(u.theme, &u.closeList).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Bottom: unit.Dp(10)}.Layout(gtx, rows[i])
		})
	}, func(gtx layout.Context) layout.Dimensions {
		if c.Phase != "blocked" {
			return layout.Dimensions{}
		}
		return u.actions(u.safety(&u.exitReturn, iconRestore, "返回處理復原", "返回程式處理未結案復原"), u.safety(&u.exitForce, iconWarning, "雙擊確定離開", "尚未復原；500 毫秒內連續兩次確定才離開"))(gtx)
	})
}
