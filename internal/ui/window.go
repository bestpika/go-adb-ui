package ui

import (
	"fmt"
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/component"
	"gioui.org/x/explorer"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/external"
)

var pages = []string{"裝置總覽", "App 與記憶體", "追蹤與歷史", "自動規則與事件", "遊戲保護與商店狀態", "連線", "工具", "採樣與安全", "關於與本機診斷", "App 與記憶體", "批次停用與啟用", "外部開啟紀錄", "App 名稱對照", "外觀與隱私", "GitHub 同步", "Google Play 商店"}

const homePage = -1
const appsPage = 9
const storePage = 10
const externalPage = 11
const catalogPage = 12
const appearancePage = 13
const githubPage = 14
const playStorePage = 15

// The UI dispatches intents; device operations and safety decisions stay in app.
type serviceActions interface {
	Send(application.Command) bool
	Emergency()
	CancelMaintenance()
}

type Window struct {
	storeEntryKey                                  string
	subfunction                                    *subfunctionDialog
	renderingBackground                            bool
	actionBars                                     map[string]*actionBarState
	actionMenu                                     *actionBarState
	popup                                          popupState
	popupAnchors                                   map[*widget.Clickable]image.Rectangle
	anchorWrites                                   []*widget.Clickable
	anchorOrigin, pageOrigin                       image.Point
	appDialog                                      appDialogState
	catalogEdit                                    map[string]*widget.Clickable
	rebuildDatabase, confirmRebuild, cancelRebuild widget.Clickable
	pairReceived                                   uint64
	pairCounter                                    uint64
	pairPending                                    string
	pairDraftEndpoint, pairDraftCode               string
	openPlay                                       func(string) error
	nameRequested                                  bool
	appIcons                                       map[string]widget.Image
	*deviceUI
	homeUI                                                                    *deviceUI
	deviceTabs                                                                map[string]*deviceUI
	tabOrder                                                                  []string
	activeTab                                                                 string
	tabButtons, closeTabButtons                                               map[string]*widget.Clickable
	newTab, homeButton, addDevice, confirmTab, cancelTab                      widget.Clickable
	tabList                                                                   widget.List
	toolsRootLoaded                                                           bool
	helpRestorePending                                                        bool
	helpFocusPending                                                          bool
	Window                                                                    *app.Window
	Service                                                                   serviceActions
	theme                                                                     *material.Theme
	snapshot                                                                  application.Snapshot
	nav                                                                       [16]widget.Clickable
	scan, emergency, themeButton, saveADB, connect                            widget.Clickable
	deviceButtons, monitorButtons, forgetButtons                              map[string]*widget.Clickable
	sideList, confirmList                                                     widget.List
	visibleNames                                                              map[string]time.Time
	playConsent, clearPlay, autoPlay                                          widget.Clickable
	importLocalPath, importDevicePath                                         widget.Editor
	importOpen, importBrowse, importLocal, importDevice                       widget.Clickable
	importExpanded                                                            bool
	importWaiting, importFocusPending                                         bool
	importClose, importBack                                                   widget.Clickable
	importList                                                                widget.List
	importReturn                                                              *widget.Clickable
	confirmGesture                                                            doubleConfirm
	importRevision                                                            uint64
	exitGesture                                                               doubleConfirm
	exitSent                                                                  bool
	importSerial                                                              string
	importDevices                                                             map[string]*widget.Clickable
	adb, endpoint, pairing                                                    widget.Editor
	localMessage                                                              string
	confirmStop, cancelStop                                                   widget.Clickable
	confirmStore, cancelStore, recoveryPage                                   widget.Clickable
	restoreButtons, exportButtons                                             map[string]*widget.Clickable
	exitReturn, exitForce, independentRecovery                                widget.Clickable
	wirelessPrepare, wirelessConfirm, wirelessCancel                          widget.Clickable
	wirelessPort                                                              widget.Editor
	tuningEditors                                                             [13]widget.Editor
	tuningLoaded                                                              bool
	saveTuning                                                                widget.Clickable
	saveEndpoint, pickADB                                                     widget.Clickable
	pickFile                                                                  func() (string, error)
	pickHTML                                                                  func() (string, error)
	pickResults                                                               chan pickResult
	pickDone                                                                  <-chan struct{}
	pickBusy                                                                  bool
	endpointButtons, forgetEndpointButtons                                    map[string]*widget.Clickable
	refreshDiagnostic, reclaimDatabase, cancelReclaim                         widget.Clickable
	menuButton, deviceMenu                                                    widget.Clickable
	menuOpen, devicesOpen, pickerOpen                                         bool
	pickerTarget                                                              int
	picker                                                                    appPickerDraft
	traceDetail                                                               *external.Event
	traceDetailClose                                                          widget.Clickable
	traceDetailList                                                           widget.List
	traceDetailReturn                                                         *widget.Clickable
	traceDetailFocusPending                                                   bool
	modalReturnFocus                                                          *widget.Clickable
	confirmationSent, focusedConfirmation                                     string
	returnFocus                                                               any
	deviceDetailButtons                                                       map[string]*widget.Clickable
	tips                                                                      tooltipState
	themeChoices                                                              [3]widget.Clickable
	helpButtons                                                               map[string]*widget.Clickable
	downloadADB, toolConfirm, toolCancel, toolDownloadCancel, toolLicense     widget.Clickable
	checkADB                                                                  widget.Clickable
	configureTools                                                            widget.Clickable
	connectionCheckVisible                                                    bool
	connectionCheckKey                                                        string
	toolDraftToken, toolDraftKind, toolDraftText, toolReceivedID              string
	toolsRoot                                                                 widget.Editor
	saveToolsRoot, pickToolsRoot                                              widget.Clickable
	pickFolder                                                                func() (string, error)
	helpText, helpTitle                                                       string
	helpReturn                                                                *widget.Clickable
	helpClose, helpOutside, helpSurface                                       widget.Clickable
	helpList                                                                  widget.List
	discover, cancelDiscover                                                  widget.Clickable
	discoveryButtons                                                          map[string]*widget.Clickable
	featureConfirm, featureCancel                                             widget.Clickable
	featureChoices                                                            map[string]*widget.Enum
	modalOutside, modalSurface                                                widget.Clickable
	closeList                                                                 widget.List
	confirmationReturn                                                        any
	githubRepo, githubFile, githubPAT, catalogSearch, catalogID, catalogAlias widget.Editor
	settingsCategory                                                          int
	catalogTable                                                              component.GridState
	aliasDialog                                                               aliasDialogState
	catalogAdd                                                                widget.Clickable
	configureGitHub                                                           widget.Clickable
	githubSave, githubSync, catalogSave                                       widget.Clickable
	githubLoaded                                                              bool
}

func (u *Window) initialize() {
	u.homeUI = newDeviceUI("")
	u.homeUI.page = homePage
	u.deviceUI = u.homeUI
	u.deviceTabs = map[string]*deviceUI{}
	u.tabButtons, u.closeTabButtons = map[string]*widget.Clickable{}, map[string]*widget.Clickable{}
	u.tabList.Axis = layout.Horizontal
	u.theme = newTheme()
	u.deviceButtons = map[string]*widget.Clickable{}
	u.monitorButtons = map[string]*widget.Clickable{}
	u.restoreButtons, u.exportButtons = map[string]*widget.Clickable{}, map[string]*widget.Clickable{}
	u.prepButtons = map[string]*widget.Clickable{}
	u.deviceDetailButtons = map[string]*widget.Clickable{}
	u.sideList.Axis, u.list.Axis, u.confirmList.Axis, u.pickerList.Axis = layout.Vertical, layout.Vertical, layout.Vertical, layout.Vertical
	for _, e := range []*widget.Editor{&u.adb, &u.endpoint, &u.pairing, &u.packageEditor, &u.rulePackage, &u.gamePackage, &u.search, &u.pickerSearch, &u.historyPackages, &u.historyRange, &u.threshold, &u.wirelessPort, &u.eventRange, &u.eventPackage, &u.eventKind, &u.eventResult, &u.importLocalPath, &u.importDevicePath} {
		e.SingleLine = true
	}
	u.historyRange.SetText("24h")
	u.wirelessPort.SetText("5555")
	u.toolsRoot.SingleLine = true
	u.helpList.Axis = layout.Vertical
	u.closeList.Axis = layout.Vertical
	u.importList.Axis = layout.Vertical
	u.traceDetailList.Axis = layout.Vertical
	u.featureChoices = map[string]*widget.Enum{}
	for _, e := range []*widget.Editor{&u.githubRepo, &u.githubFile, &u.githubPAT, &u.catalogSearch, &u.catalogID, &u.catalogAlias} {
		e.SingleLine = true
	}
	u.githubPAT.Mask = '•'
	u.githubFile.SetText("app-names.json")
}

func Run(service *application.Application, smoke time.Duration) error {
	w := new(app.Window)
	w.Option(app.Title("Go ADB UI — RAM 與遊戲保護"), app.Size(1440, 780), app.MinSize(680, 480))
	u := &Window{Window: w, Service: service, theme: newTheme()}
	u.initialize()
	files := explorer.NewExplorer(w)
	done := make(chan struct{})
	defer close(done)
	u.pickDone, u.pickResults = done, make(chan pickResult, 1)
	u.pickFile = func() (string, error) { return chooseExecutable(files) }
	u.pickHTML = func() (string, error) { return chooseHTML(files) }
	u.pickFolder = files.ChooseFolder
	service.SetInvalidate(w.Invalidate)
	if smoke > 0 {
		go func() { time.Sleep(smoke); w.Perform(system.ActionClose) }()
	}
	var ops op.Ops
	for {
		event := w.Event()
		files.ListenEvents(event)
		switch e := event.(type) {
		case *app.ClosingEvent:
			if u.snapshot.Closing == nil || u.snapshot.Closing.Phase != "ready" {
				e.Abort()
				service.RequestClose()
			}
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			for {
				select {
				case s := <-service.Updates:
					u.snapshot = s
					if !u.githubLoaded {
						u.githubRepo.SetText(s.Settings.GitHubRepo)
						if s.Settings.GitHubFile != "" {
							u.githubFile.SetText(s.Settings.GitHubFile)
						}
						u.githubLoaded = true
					}
					u.receiveToolDownload()
					if !u.tuningLoaded {
						for i, n := range tuningValues(s.Settings.Tuning()) {
							u.tuningEditors[i].SingleLine = true
							u.tuningEditors[i].SetText(strconv.FormatInt(n, 10))
						}
						u.tuningLoaded = true
					}
					if u.adb.Text() == "" {
						u.adb.SetText(s.Settings.ADB)
					}
					if !u.toolsRootLoaded {
						if root, err := s.Settings.ToolDirectory(); err == nil {
							u.toolsRoot.SetText(root)
							u.toolsRootLoaded = true
						}
					}
				default:
					goto drained
				}
			}
		drained:
			u.receiveFileSelection()
			if u.snapshot.Closing != nil && u.snapshot.Closing.Phase == "ready" {
				w.Perform(system.ActionClose)
			}
			gtx := app.NewContext(&ops, e)
			u.update(gtx)
			u.layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

func (u *Window) send(c application.Command) bool {
	if u.Service == nil || !u.Service.Send(c) {
		u.localMessage = "操作佇列已滿，請稍後再試"
		return false
	}
	u.localMessage = ""
	switch c.Kind {
	case "prepare-rebuild":
		u.confirmationReturn = &u.rebuildDatabase
	case "prepare-wireless":
		u.confirmationReturn = &u.wirelessPrepare
	case "prepare-store-disable":
		u.confirmationReturn = &u.prepareStore
	case "prepare-store-independent", "prepare-store-enable":
		u.confirmationReturn = &u.independentStore
	case "prepare-store-restore":
		u.confirmationReturn = u.restoreButtons[c.Text]
	case "prepare-stop":
		u.confirmationReturn = &u.prepareStop
	case "prepare-prep-stop":
		u.confirmationReturn = u.prepButtons[c.Package]
	}
	return true
}

func (u *Window) current() application.View {
	for _, v := range u.snapshot.Devices {
		if v.Serial == u.selected {
			return v
		}
	}
	return application.View{}
}

func (u *Window) selectDevice(serial string) {
	u.openDeviceTab(serial)
}

func (u *Window) navigate(page int) {
	u.subfunction, u.actionMenu = nil, nil
	u.appDialog.open = false
	u.modalReturnFocus = nil
	if u.deviceUI != nil {
		u.installedUnit.open = false
		u.traceScopeOpen = false
	}
	u.traceDetail = nil
	for i, route := range settingsPages {
		if page == route {
			u.settingsCategory = i
		}
	}
	u.aliasDialog.open = false
	u.page, u.menuOpen, u.pickerOpen, u.devicesOpen = page, false, false, false
	u.connectionCheckVisible = false
	u.storeEntryKey = ""
	u.list.Position = layout.Position{}
	u.toolbarList.Position = layout.Position{}
	if page == externalPage && u.activeTab == "" {
		u.queryTraceHistory(false)
	}
}

func (u *Window) update(gtx layout.Context) {
	u.syncTabs()
	u.updateStoreEntry()
	if u.snapshot.PairSuccess != u.pairReceived {
		u.pairReceived = u.snapshot.PairSuccess
		if u.pairPending != "" && u.snapshot.PairRequestID == u.pairPending {
			if u.endpoint.Text() == u.pairDraftEndpoint && u.pairing.Text() == u.pairDraftCode {
				u.pairing.SetText("")
			}
			u.pairDraftEndpoint, u.pairDraftCode, u.pairPending = "", "", ""
		}
	}
	if u.emergency.Clicked(gtx) && u.Service != nil {
		u.Service.Emergency()
	}
	if u.recoveryPage.Clicked(gtx) {
		u.helpText = ""
		u.cancelConfirmations()
		u.showHome()
		u.navigate(4)
	}
	if u.themeButton.Clicked(gtx) && !u.modalOpen() {
		u.send(application.Command{Kind: "theme", Text: nextTheme(u.snapshot.Settings.Theme)})
	}
	if u.modalOpen() {
		u.discardModalBackground(gtx)
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			if u.snapshot.Closing != nil {
				continue
			}
			if u.confirmationKey() == "" && u.subfunction != nil {
				u.closeSubfunction()
				continue
			}
			if u.actionMenu != nil {
				u.closeActionMenu()
				continue
			}
			if u.importExpanded && u.confirmationKey() == "" {
				u.closeNameImport()
				continue
			}
			if u.helpText != "" {
				u.closeHelp(gtx)
				continue
			}
			if u.pickerOpen {
				u.closeAppPicker(gtx, false)
				continue
			}
			if u.aliasDialog.open {
				u.closeAliasDialog()
				continue
			}
			if u.appDialog.open {
				u.closeAppDialog()
				continue
			}
			if u.installedUnit.open || u.traceScopeOpen {
				u.closeInlinePopup()
				continue
			}
			if u.traceDetail != nil {
				u.closeTraceDetail(gtx)
				continue
			}
			if u.confirmationKey() == "" && u.snapshot.Closing == nil && u.closeLanguage(gtx) {
				continue
			}
			u.cancelConfirmations()
			u.pickerOpen, u.menuOpen, u.devicesOpen = false, false, false
		}
	}
	u.updateConfirmation(gtx)
	if u.snapshot.Closing != nil {
		u.subfunction, u.actionMenu = nil, nil
		u.exitGesture.observe(fmt.Sprintf("exit/%#v", *u.snapshot.Closing))
		u.importExpanded, u.importWaiting = false, false
		u.closeInlinePopup()
		u.appDialog.open = false
		u.aliasDialog.open = false
		u.connectionCheckVisible = false
		u.helpText = ""
		u.pickerOpen, u.traceDetail = false, nil
		if u.exitReturn.Clicked(gtx) {
			u.exitGesture.reset()
			u.send(application.Command{Kind: "exit-return"})
		}
		if u.exitForce.Clicked(gtx) && u.snapshot.Closing.Phase == "blocked" && !u.exitSent {
			if u.exitGesture.accept(gtx.Now, fmt.Sprintf("exit/%#v", *u.snapshot.Closing)) {
				u.exitSent = u.send(application.Command{Kind: "exit-force", Confirmed: true})
			}
		}
		return
	}
	u.exitGesture.reset()
	u.exitSent = false
	if u.confirmationKey() != "" {
		u.subfunction, u.actionMenu = nil, nil
		u.closeInlinePopup()
		u.appDialog.open = false
		u.aliasDialog.open = false
		u.helpText = ""
		u.pickerOpen, u.traceDetail = false, nil
		return
	}
	if u.importExpanded {
		u.receiveFileSelection()
		u.updateNameImport(gtx)
		return
	}
	if u.subfunction != nil {
		u.updateSubfunction(gtx)
		return
	}
	if u.actionMenu != nil {
		b := u.updateActionMenu(gtx)
		if b == nil {
			return
		}
		b.Click()
	}
	if u.helpText != "" {
		if u.helpClose.Clicked(gtx) || u.helpOutside.Clicked(gtx) {
			u.closeHelp(gtx)
		}
		return
	}
	if u.pickerOpen {
		u.updateAppPicker(gtx)
		return
	}
	if u.aliasDialog.open {
		u.updateAliasDialog(gtx)
		return
	}
	if u.appDialog.open {
		u.updateAppDialog(gtx)
		return
	}
	if u.traceDetail != nil {
		for u.modalOutside.Clicked(gtx) {
		}
		for u.modalSurface.Clicked(gtx) {
		}
		if u.traceDetailClose.Clicked(gtx) {
			u.closeTraceDetail(gtx)
		}
		return
	}
	if u.installedUnit.open || u.traceScopeOpen {
		u.updateInlinePopup(gtx)
		return
	}
	u.updateNameImport(gtx)
	if u.importExpanded {
		return
	}
	if u.updateSubfunctionTriggers(gtx) || u.updateActionBarTriggers(gtx) {
		return
	}
	previous := u.deviceUI
	u.updateTabs(gtx)
	if u.appDialog.open {
		return
	}
	if previous != u.deviceUI {
		return
	}
	if u.updatePickerTriggers(gtx) {
		return
	}
	u.installedUnit.update(gtx)
	if u.installedUnit.open {
		u.beginPopup(&u.installedUnit.toggle)
		return
	}
	u.updateFeatures(gtx)
	if u.traceDetail != nil || u.aliasDialog.open || u.traceScopeOpen {
		return
	}
	if u.pickToolsRoot.Clicked(gtx) {
		u.startFileSelection("tools")
	}
	if u.saveToolsRoot.Clicked(gtx) {
		u.send(application.Command{Kind: "tool-directory", Text: u.toolsRoot.Text()})
	}
	u.updateDiscovery(gtx)
	u.updateToolDownloads(gtx)
	if u.menuButton.Clicked(gtx) {
		u.menuOpen = !u.menuOpen
	}
	if u.deviceMenu.Clicked(gtx) {
		u.showHome()
	}
	for i := range u.nav {
		if u.nav[i].Clicked(gtx) {
			u.navigate(i)
		}
	}
	for serial, b := range u.deviceButtons {
		if b.Clicked(gtx) {
			u.selectDevice(serial)
		}
	}
	if u.pickerOpen || u.traceDetail != nil {
		return
	}
	for i, mode := range themeModes {
		if u.themeChoices[i].Clicked(gtx) {
			u.send(application.Command{Kind: "theme", Text: mode})
		}
	}
	for i := range u.ruleTabs {
		if u.ruleTabs[i].Clicked(gtx) {
			u.ruleTab = i
			u.list.Position = layout.Position{}
		}
	}
	for i, text := range []string{"1h", "6h", "24h", "168h"} {
		if u.historyPresets[i].Clicked(gtx) {
			u.historyRange.SetText(text)
		}
	}
	for pkg, b := range u.legendButtons {
		if b.Clicked(gtx) {
			u.hiddenSeries[pkg] = !u.hiddenSeries[pkg]
		}
	}
	for pkg, b := range u.rankTargetButtons {
		if b.Clicked(gtx) {
			u.packageEditor.SetText(pkg)
			u.navigate(2)
		}
	}
	if u.pickADB.Clicked(gtx) {
		u.startFileSelection("adb")
	}
	u.updateEndpoints(gtx)
	if u.scan.Clicked(gtx) {
		u.send(application.Command{Kind: "scan"})
	}
	if u.refreshDiagnostic.Clicked(gtx) {
		u.send(application.Command{Kind: "local-diagnostics"})
	}
	if u.rebuildDatabase.Clicked(gtx) {
		u.send(application.Command{Kind: "prepare-rebuild"})
	}
	if u.reclaimDatabase.Clicked(gtx) {
		u.send(application.Command{Kind: "prepare-reclaim"})
	}
	if u.cancelReclaim.Clicked(gtx) && u.Service != nil {
		u.Service.CancelMaintenance()
	}
	if u.saveTuning.Clicked(gtx) {
		u.submitTuning()
	}
	if u.wirelessPrepare.Clicked(gtx) {
		u.send(application.Command{Kind: "prepare-wireless", Serial: u.selected, Text: u.wirelessPort.Text()})
	}
	if u.preparation.Clicked(gtx) {
		u.send(application.Command{Kind: "game-preparation", Serial: u.selected})
	}
	for pkg, b := range u.prepButtons {
		if b.Clicked(gtx) {
			u.send(application.Command{Kind: "prepare-prep-stop", Serial: u.selected, Package: pkg})
		}
	}
	if u.rootMemory.Clicked(gtx) {
		u.send(application.Command{Kind: "prepare-root-memory", Serial: u.selected, Package: u.packageEditor.Text()})
	}
	for _, a := range []struct {
		b          *widget.Clickable
		kind, text string
	}{
		{&u.ruleAllow, "rule-allow", ""}, {&u.ruleThreshold, "rule-threshold", u.threshold.Text()}, {&u.ruleLow, "rule-low", ""},
		{&u.ruleObserve, "rule-mode", "observe"}, {&u.ruleDisabled, "rule-mode", "disabled"}, {&u.ruleArmed, "rule-mode", "armed"},
	} {
		if a.b.Clicked(gtx) {
			kind := a.kind
			if a.text == "armed" {
				kind = "prepare-rule-arm"
			}
			u.send(application.Command{Kind: kind, Text: a.text, Serial: u.selected, Package: u.rulePackage.Text()})
			if a.text == "armed" {
			}
		}
	}
	if u.independentRecovery.Clicked(gtx) {
		u.send(application.Command{Kind: "rescue-independent", Confirmed: true})
	}
	if u.prepareStore.Clicked(gtx) {
		u.send(application.Command{Kind: "prepare-store-disable", Serial: u.selected})
	}
	if u.independentStore.Clicked(gtx) {
		v := u.current()
		if storeActionReason(v) == "" {
			kind := "prepare-store-independent"
			if v.Store.Enabled >= 2 {
				kind = "prepare-store-enable"
			}
			u.send(application.Command{Kind: kind, Serial: u.selected})
		}
	}
	if u.refreshStore.Clicked(gtx) {
		u.send(application.Command{Kind: "store-status", Serial: u.selected})
	}
	for id, b := range u.restoreButtons {
		if b.Clicked(gtx) {
			u.send(application.Command{Kind: "prepare-store-restore", Serial: u.recoverySerial(id), Text: id})
		}
	}
	for id, b := range u.exportButtons {
		if b.Clicked(gtx) {
			u.send(application.Command{Kind: "export-recovery", Text: id})
		}
	}
	if u.prepareStop.Clicked(gtx) {
		u.send(application.Command{Kind: "prepare-stop", Serial: u.selected, Package: u.packageEditor.Text()})
	}
	for _, a := range []struct {
		b          *widget.Clickable
		kind, text string
	}{
		{&u.gameStart, "game-start", ""}, {&u.gameEnd, "game-end", ""}, {&u.gameAd, "game-mark", "ad"}, {&u.gameRestart, "game-mark", "restart"},
		{&u.gameExits, "game-exits", ""}, {&u.rewardOK, "game-mark", "reward-ok"}, {&u.rewardFailed, "game-mark", "reward-failed"}, {&u.resetReward, "game-reset-block", ""},
	} {
		if a.b.Clicked(gtx) {
			u.send(application.Command{Kind: a.kind, Text: a.text, Serial: u.selected, Package: u.gamePackage.Text(), Confirmed: true})
		}
	}
	for _, a := range []struct {
		b               *widget.Clickable
		kind, text, pkg string
	}{
		{&u.lookupName, "name", "", u.packageEditor.Text()}, {&u.lookupPlay, "play-name", "", u.packageEditor.Text()},
		{&u.saveADB, "adb", u.adb.Text(), ""},
		{&u.track, "track", "", u.packageEditor.Text()}, {&u.protect, "protect", "", u.gamePackage.Text()}, {&u.history, "history", u.historyRange.Text(), u.historyPackages.Text()},
	} {
		if a.b.Clicked(gtx) {
			u.send(application.Command{Kind: a.kind, Text: a.text, Package: a.pkg, Serial: u.selected})
		}
	}
	if u.connect.Clicked(gtx) {
		endpoint, code := strings.TrimSpace(u.endpoint.Text()), strings.TrimSpace(u.pairing.Text())
		if code == "" {
			u.send(application.Command{Kind: "connect", Text: endpoint})
		} else {
			u.pairCounter++
			request := fmt.Sprintf("pair-%d", u.pairCounter)
			if u.send(application.Command{Kind: "pair", Text: endpoint + " " + code, RequestID: request}) {
				u.pairDraftEndpoint, u.pairDraftCode, u.pairPending = u.endpoint.Text(), u.pairing.Text(), request
			}
		}
	}
	if u.playConsent.Clicked(gtx) {
		u.send(application.Command{Kind: "play-consent", Confirmed: !u.snapshot.Settings.PlayConsent})
	}
	if u.clearPlay.Clicked(gtx) {
		u.send(application.Command{Kind: "play-clear"})
	}
	for serial, b := range u.monitorButtons {
		if b.Clicked(gtx) {
			u.selectDevice(serial)
			u.send(application.Command{Kind: "monitor", Serial: serial})
		}
	}
	for id, b := range u.forgetButtons {
		if b.Clicked(gtx) {
			u.send(application.Command{Kind: "forget-monitor", Text: id})
		}
	}
	if u.events.Clicked(gtx) {
		u.queryEvents()
	}
	if u.eventNext.Clicked(gtx) {
		u.send(application.Command{Kind: "events-next"})
	}
	u.updateActiveADB(gtx)
}

func mib(v int64) string { return fmt.Sprintf("%.1f MiB", float64(v)/(1<<20)) }
func optionalMiB(v *int64) string {
	if v == nil {
		return "不可取得"
	}
	return mib(*v)
}
