package ui

import (
	"fmt"
	"slices"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/component"
	"gioui.org/x/outlay"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

// Each tab owns editor/list instances, rather than copying live Gio widgets.
// Switching tabs does not grant consent or carry drafts to another device.
type deviceUI struct {
	toolbarList                                                                                           widget.List
	traceScopeOpen                                                                                        bool
	traceScopeToggle                                                                                      widget.Clickable
	traceScopeMenu                                                                                        component.MenuState
	traceScopeSearch                                                                                      widget.Editor
	installedTable, controlTable, traceTable                                                              component.GridState
	appActions                                                                                            map[string]*appRowActions
	appSortName, appSortMemory, appFilterReset                                                            widget.Clickable
	appSortAscending                                                                                      bool
	installedRenderedKeys                                                                                 []string
	installedCriteria                                                                                     string
	appUnattributed                                                                                       widget.Clickable
	controlRemove, controlAll, controlNone                                                                widget.Clickable
	traceScope                                                                                            string
	traceScopeButtons                                                                                     map[string]*widget.Clickable
	traceCurrent                                                                                          widget.Clickable
	traceQuery, traceHours                                                                                widget.Editor
	track, protect, history, events, lookupName, lookupPlay, saveAlias, prepareStop                       widget.Clickable
	gameStart, gameEnd, gameAd, gameRestart, rewardOK, rewardFailed, resetReward, gameExits, prepareStore widget.Clickable
	ruleAllow, ruleThreshold, ruleLow, ruleObserve, ruleDisabled, ruleArmed, rootMemory, preparation      widget.Clickable
	eventNext, appPicker, pickerClose, chartInput                                                         widget.Clickable
	prepButtons, historyMarkerButtons, rankButtons, rankTargetButtons, legendButtons                      map[string]*widget.Clickable
	eventButtons                                                                                          map[int64]*widget.Clickable
	historyPresets                                                                                        [4]widget.Clickable
	ruleTabs                                                                                              [2]widget.Clickable
	advanced                                                                                              [3]widget.Clickable
	page                                                                                                  int
	selected                                                                                              string
	list, pickerList                                                                                      widget.List
	search, packageEditor, rulePackage, gamePackage, historyPackages, historyRange, threshold             widget.Editor
	eventRange, eventPackage, eventKind, eventResult, pickerSearch, installedSearch                       widget.Editor
	installedMinKB                                                                                        widget.Editor
	installedUnit                                                                                         memoryUnitSelect
	pickerTracking, pickerAudit, pickerTrace, pickerControl, pickerTraceHistory                           widget.Clickable
	traceTabs                                                                                             [2]widget.Clickable
	traceTab                                                                                              int
	traceHistoryAll                                                                                       widget.Bool
	traceHistorySelected                                                                                  map[string]*widget.Bool
	traceTimePresets                                                                                      [4]widget.Clickable
	traceDetails                                                                                          map[string]*widget.Clickable
	traceLivePosition, traceHistoryPosition                                                               outlay.AxisPosition
	traceRenderedKeys                                                                                     []string
	eventAll, rankByName, runningOnly, memoryOnly                                                         widget.Bool
	chartScope                                                                                            string
	ruleTab, chartIndex, installedFilter                                                                  int
	chartSelected                                                                                         bool
	hiddenSeries                                                                                          map[string]bool
	installedRefresh                                                                                      widget.Clickable
	rankingRefresh, monitorCurrent, retryClose                                                            widget.Clickable
	installedCancel, reopenDevice                                                                         widget.Clickable
	independentStore, refreshStore                                                                        widget.Clickable
	installedFilters                                                                                      [3]widget.Clickable
	copyPackages, playLinks                                                                               map[string]*widget.Clickable
	traceStart, traceStop, traceHistory, traceNext, appDisable, appRestore                                widget.Clickable
	traceAll, traceReveal                                                                                 widget.Bool
	traceSelected, controlSelected                                                                        map[string]*widget.Bool
	traceLinks                                                                                            map[string]*widget.Clickable
}

func newDeviceUI(serial string) *deviceUI {
	d := &deviceUI{page: appsPage, selected: serial, appActions: map[string]*appRowActions{}, hiddenSeries: map[string]bool{}, copyPackages: map[string]*widget.Clickable{}, playLinks: map[string]*widget.Clickable{}, rankButtons: map[string]*widget.Clickable{}, rankTargetButtons: map[string]*widget.Clickable{}}
	d.list.Axis, d.pickerList.Axis = layout.Vertical, layout.Vertical
	d.toolbarList.Axis = layout.Vertical
	for _, e := range []*widget.Editor{&d.search, &d.packageEditor, &d.rulePackage, &d.gamePackage, &d.historyPackages, &d.historyRange, &d.threshold, &d.eventRange, &d.eventPackage, &d.eventKind, &d.eventResult, &d.pickerSearch, &d.installedSearch, &d.installedMinKB} {
		e.SingleLine = true
	}
	d.historyRange.SetText("24h")
	d.prepButtons = map[string]*widget.Clickable{}
	d.traceSelected, d.controlSelected = map[string]*widget.Bool{}, map[string]*widget.Bool{}
	d.traceLinks = map[string]*widget.Clickable{}
	d.traceAll.Value = true
	d.traceHistoryAll.Value = true
	d.traceHistorySelected = map[string]*widget.Bool{}
	d.traceDetails = map[string]*widget.Clickable{}
	d.traceScopeButtons = map[string]*widget.Clickable{}
	d.traceQuery.SingleLine = true
	d.traceHours.SingleLine = true
	d.traceHours.SetText("168")
	return d
}

func (u *Window) showHome() {
	u.subfunction, u.actionMenu = nil, nil
	u.closeInlinePopup()
	u.appDialog.open = false
	u.aliasDialog.open = false
	u.modalReturnFocus = nil
	u.traceDetail = nil
	u.cancelVisibleName()
	u.deviceUI, u.activeTab = u.homeUI, ""
	u.storeEntryKey = ""
	u.pickerOpen, u.menuOpen, u.devicesOpen = false, false, false
}

func (u *Window) openDeviceTab(serial string) {
	u.subfunction, u.actionMenu = nil, nil
	u.closeInlinePopup()
	u.appDialog.open = false
	u.aliasDialog.open = false
	u.modalReturnFocus = nil
	u.traceDetail = nil
	u.cancelVisibleName()
	for _, v := range u.snapshot.Devices {
		if v.Serial == serial && u.aliasTabOpen(v.AliasOf) {
			serial = v.AliasOf
			break
		}
	}
	d := u.deviceTabs[serial]
	if d == nil {
		d = newDeviceUI(serial)
		u.deviceTabs[serial] = d
		u.tabOrder = append(u.tabOrder, serial)
	}
	u.deviceUI, u.activeTab = d, serial
	u.storeEntryKey = ""
	u.pickerOpen, u.devicesOpen, u.menuOpen = false, false, false
	u.send(application.Command{Kind: "open-device", Serial: serial})
}

func (u *Window) syncTabs() {
	for _, v := range u.snapshot.Devices {
		if u.deviceTabs[v.Serial] == nil {
			continue
		}
		aliasOpen := u.aliasTabOpen(v.AliasOf)
		if aliasOpen {
			if u.deviceTabs[v.AliasOf] == nil {
				d := u.deviceTabs[v.Serial]
				d.selected = v.AliasOf
				u.deviceTabs[v.AliasOf] = d
				u.tabOrder = append(u.tabOrder, v.AliasOf)
			}
			if u.activeTab == v.Serial {
				u.deviceUI, u.activeTab = u.deviceTabs[v.AliasOf], v.AliasOf
			}
		}
		if v.BrowseStatus == "closed" || aliasOpen {
			delete(u.deviceTabs, v.Serial)
			u.tabOrder = slices.DeleteFunc(u.tabOrder, func(s string) bool { return s == v.Serial })
			if u.activeTab == v.Serial {
				u.showHome()
			}
		}
	}
}

func (u *Window) aliasTabOpen(serial string) bool {
	if serial == "" {
		return false
	}
	for _, v := range u.snapshot.Devices {
		if v.Serial == serial {
			return v.Opened && v.BrowseStatus != "closed"
		}
	}
	return false
}

func (u *Window) updateTabs(gtx layout.Context) {
	if u.newTab.Clicked(gtx) || u.homeButton.Clicked(gtx) {
		u.showHome()
		u.navigate(homePage)
	}
	if u.addDevice.Clicked(gtx) {
		u.showHome()
		u.showSettings(settingsConnection)
	}
	for serial, b := range u.tabButtons {
		if b.Clicked(gtx) {
			u.closeInlinePopup()
			u.subfunction, u.actionMenu = nil, nil
			u.appDialog.open = false
			u.cancelVisibleName()
			u.aliasDialog.open = false
			u.modalReturnFocus = nil
			u.pickerOpen = false
			u.traceDetail = nil
			u.deviceUI, u.activeTab = u.deviceTabs[serial], serial
			u.storeEntryKey = ""
			u.menuOpen = false
		}
	}
	for serial, b := range u.closeTabButtons {
		if b.Clicked(gtx) {
			u.send(application.Command{Kind: "prepare-tab-close", Serial: serial})
		}
	}
	u.updateInstalled(gtx)
}

func (u *Window) cancelVisibleName() {
	if u.activeTab != "" {
		u.send(application.Command{Kind: "cancel-name-visible"})
	}
	u.visibleNames = map[string]time.Time{}
}

func (u *Window) tabNavigation(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		list := material.List(u.theme, &u.tabList)
		list.AnchorStrategy = material.Overlay
		return list.Layout(gtx, len(u.tabOrder)+2, func(gtx layout.Context, i int) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			if i == 0 {
				return u.tabChoice(&u.homeButton, "所有裝置及連線", u.activeTab == "")(gtx)
			}
			if i == len(u.tabOrder)+1 {
				return u.iconAction(&u.newTab, iconAdd, "新增標籤", "顯示所有裝置，選取後才開啟標籤", false, false)(gtx)
			}
			serial := u.tabOrder[i-1]
			if u.tabButtons[serial] == nil {
				u.tabButtons[serial] = &widget.Clickable{}
				u.closeTabButtons[serial] = &widget.Clickable{}
			}
			label := serial
			for _, v := range u.snapshot.Devices {
				if v.Serial == serial {
					if v.Model != "" {
						label = fmt.Sprintf("%s · 使用者 %d", abbreviated(v.Model, 16), v.Identity.User)
					}
					status := map[string]string{"connecting": "連線中", "ready": "已連線", "loading": "讀取中", "failed": "連線失敗", "closing": "結束中", "close-failed": "關閉失敗"}[v.BrowseStatus]
					if status != "" {
						label += " · " + status
					}
					break
				}
			}
			return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(u.tabChoice(u.tabButtons[serial], label, u.activeTab == serial)), layout.Rigid(u.iconButton(u.closeTabButtons[serial], iconStop, "關閉裝置標籤："+serial)))
			})
		})
	})
}

func (u *Window) tabChoice(b *widget.Clickable, label string, selected bool) layout.Widget {
	return u.tabStyle(b, label, selected)
}

func (u *Window) recoverySerial(operation string) string {
	for _, p := range u.snapshot.Pending {
		if p.ID != operation {
			continue
		}
		for _, v := range u.snapshot.Devices {
			if v.Identity.ID == p.Device && v.Identity.User == p.User && v.Identity.Session != "" && (v.Opened || v.Selected) {
				return v.Serial
			}
		}
	}
	return ""
}
