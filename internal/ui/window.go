package ui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/explorer"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/buildinfo"
)

var pages = []string{"裝置總覽", "裝置分析", "追蹤與歷史", "自動規則與事件", "遊戲保護與商店狀態", "設定"}

type Window struct {
	Window                                                                                  *app.Window
	Service                                                                                 *application.Application
	theme                                                                                   *material.Theme
	snapshot                                                                                application.Snapshot
	nav                                                                                     [6]widget.Clickable
	scan, emergency, themeButton, saveADB, connect, pair, track, protect, history, events   widget.Clickable
	deviceButtons                                                                           map[string]*widget.Clickable
	monitorButtons                                                                          map[string]*widget.Clickable
	forgetButtons                                                                           map[string]*widget.Clickable
	sideList                                                                                widget.List
	appButtons                                                                              map[string]*widget.Clickable
	visibleNames                                                                            map[string]time.Time
	saveAAPT, lookupName, lookupPlay, playConsent, clearPlay, saveAlias                     widget.Clickable
	aapt2, alias, search                                                                    widget.Editor
	page                                                                                    int
	selected                                                                                string
	adb, endpoint, pairing, packageEditor                                                   widget.Editor
	list                                                                                    widget.List
	localMessage                                                                            string
	prepareStop, confirmStop, cancelStop                                                    widget.Clickable
	foregroundConsent                                                                       widget.Bool
	protectedConsent                                                                        widget.Bool
	stopToken                                                                               string
	gameStart, gameEnd, gameAd, gameRestart, rewardOK, rewardFailed, resetReward, gameExits widget.Clickable
	prepareStore, confirmStore, cancelStore, recoveryPage                                   widget.Clickable
	restoreButtons, exportButtons                                                           map[string]*widget.Clickable
	storeConsent                                                                            widget.Bool
	storeToken                                                                              string
	exitReturn, exitForce                                                                   widget.Clickable
	independentRecovery                                                                     widget.Clickable
	ruleAllow, ruleThreshold, ruleLow, ruleObserve, ruleDisabled, ruleArmed                 widget.Clickable
	ruleConsent                                                                             widget.Bool
	threshold                                                                               widget.Editor
	rootMemory                                                                              widget.Clickable
	rootConsent                                                                             widget.Bool
	preparation                                                                             widget.Clickable
	prepButtons                                                                             map[string]*widget.Clickable
	wirelessPrepare, wirelessConfirm, wirelessCancel                                        widget.Clickable
	wirelessConsent                                                                         widget.Bool
	wirelessPort                                                                            widget.Editor
	wirelessToken                                                                           string
	tuningEditors                                                                           [15]widget.Editor
	tuningLoaded                                                                            bool
	saveTuning                                                                              widget.Clickable
	historyPackages, historyRange                                                           widget.Editor
	saveEndpoint                                                                            widget.Clickable
	pickADB, pickAAPT                                                                       widget.Clickable
	pickFile                                                                                func() (string, error)
	pickResults                                                                             chan pickResult
	pickDone                                                                                <-chan struct{}
	pickBusy                                                                                bool
	endpointButtons, forgetEndpointButtons                                                  map[string]*widget.Clickable
	eventRange, eventPackage, eventKind, eventResult                                        widget.Editor
	eventAll                                                                                widget.Bool
	eventNext                                                                               widget.Clickable
	eventButtons                                                                            map[int64]*widget.Clickable
	eventExpanded                                                                           int64
	historyMarkerButtons                                                                    map[string]*widget.Clickable
	historyMarkerExpanded                                                                   string
	rankButtons, rankTargetButtons                                                          map[string]*widget.Clickable
	rankExpanded                                                                            string
	rankByName                                                                              widget.Bool
	settingsTabs                                                                            [3]widget.Clickable
	settingsTab                                                                             int
	refreshDiagnostic                                                                       widget.Clickable
	reclaimDatabase, cancelReclaim                                                          widget.Clickable
	reclaimConsent                                                                          widget.Bool
}

func Run(service *application.Application, smoke time.Duration) error {
	w := new(app.Window)
	w.Option(app.Title("Go ADB UI — RAM 與遊戲保護"), app.Size(unit.Dp(1200), unit.Dp(780)), app.MinSize(unit.Dp(680), unit.Dp(480)))
	u := &Window{Window: w, Service: service, theme: material.NewTheme(), deviceButtons: map[string]*widget.Clickable{}, appButtons: map[string]*widget.Clickable{}}
	files := explorer.NewExplorer(w)
	done := make(chan struct{})
	defer close(done)
	u.pickDone = done
	u.pickResults = make(chan pickResult, 1)
	u.pickFile = func() (string, error) { return chooseExecutable(files) }
	u.theme.TextSize = 14
	u.restoreButtons = map[string]*widget.Clickable{}
	u.exportButtons = map[string]*widget.Clickable{}
	u.prepButtons = map[string]*widget.Clickable{}
	u.monitorButtons = map[string]*widget.Clickable{}
	u.sideList.Axis = layout.Vertical
	u.list.Axis = layout.Vertical
	u.adb.SingleLine = true
	u.endpoint.SingleLine = true
	u.pairing.SingleLine = true
	u.packageEditor.SingleLine = true
	u.aapt2.SingleLine = true
	u.alias.SingleLine = true
	u.search.SingleLine = true
	u.historyPackages.SingleLine, u.historyRange.SingleLine = true, true
	u.historyRange.SetText("24h")
	for _, e := range []*widget.Editor{&u.eventRange, &u.eventPackage, &u.eventKind, &u.eventResult} {
		e.SingleLine = true
	}
	u.threshold.SingleLine = true
	u.wirelessPort.SingleLine = true
	u.wirelessPort.SetText("5555")
	u.pairing.Mask = '•'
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
					if u.aapt2.Text() == "" {
						u.aapt2.SetText(s.Settings.AAPT2)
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
func (u *Window) send(c application.Command) {
	if !u.Service.Send(c) {
		u.localMessage = "操作佇列已滿，請稍後再試"
	} else {
		u.localMessage = ""
	}
}
func (u *Window) update(gtx layout.Context) {
	for i := range u.settingsTabs {
		if u.settingsTabs[i].Clicked(gtx) {
			u.settingsTab = i
			u.list.Position = layout.Position{}
		}
	}
	if u.refreshDiagnostic.Clicked(gtx) {
		u.send(application.Command{Kind: "local-diagnostics"})
	}
	if u.reclaimDatabase.Clicked(gtx) {
		u.send(application.Command{Kind: "reclaim", Confirmed: u.reclaimConsent.Value})
		u.reclaimConsent.Value = false
	}
	if u.cancelReclaim.Clicked(gtx) && u.Service != nil {
		u.Service.CancelMaintenance()
	}
	for key, b := range u.rankButtons {
		if b.Clicked(gtx) {
			if u.rankExpanded == key {
				u.rankExpanded = ""
			} else {
				u.rankExpanded = key
			}
		}
	}
	for pkg, b := range u.rankTargetButtons {
		if b.Clicked(gtx) {
			u.packageEditor.SetText(pkg)
			u.page = 2
		}
	}
	for id, b := range u.historyMarkerButtons {
		if b.Clicked(gtx) {
			if u.historyMarkerExpanded == id {
				u.historyMarkerExpanded = ""
			} else {
				u.historyMarkerExpanded = id
			}
		}
	}
	if u.pickADB.Clicked(gtx) {
		u.startFileSelection("adb")
	}
	if u.pickAAPT.Clicked(gtx) {
		u.startFileSelection("aapt2")
	}
	u.updateEndpoints(gtx)
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.cancelConfirmations()
		}
	}
	if u.saveTuning.Clicked(gtx) {
		u.submitTuning()
	}
	if p := u.snapshot.WirelessConfirmation; p != nil && p.Token != u.wirelessToken {
		u.wirelessToken = p.Token
		u.wirelessConsent.Value = false
		u.list.Position = layout.Position{}
	}
	if u.wirelessPrepare.Clicked(gtx) {
		u.send(application.Command{Kind: "prepare-wireless", Serial: u.selected, Text: u.wirelessPort.Text()})
	}
	if u.wirelessCancel.Clicked(gtx) {
		u.send(application.Command{Kind: "cancel-wireless"})
	}
	if p := u.snapshot.WirelessConfirmation; p != nil && u.wirelessConfirm.Clicked(gtx) {
		u.send(application.Command{Kind: "confirm-wireless", Text: p.Token, Confirmed: u.wirelessConsent.Value})
	}
	if u.preparation.Clicked(gtx) {
		u.send(application.Command{Kind: "game-preparation", Serial: u.selected})
	}
	for pkg, button := range u.prepButtons {
		if button.Clicked(gtx) {
			u.send(application.Command{Kind: "prepare-prep-stop", Serial: u.selected, Package: pkg})
		}
	}
	if u.rootMemory.Clicked(gtx) {
		u.send(application.Command{Kind: "root-memory", Serial: u.selected, Package: u.packageEditor.Text(), Confirmed: u.rootConsent.Value})
		u.rootConsent.Value = false
	}
	for _, action := range []struct {
		button     *widget.Clickable
		kind, text string
	}{
		{&u.ruleAllow, "rule-allow", ""}, {&u.ruleThreshold, "rule-threshold", u.threshold.Text()}, {&u.ruleLow, "rule-low", ""},
		{&u.ruleObserve, "rule-mode", "observe"}, {&u.ruleDisabled, "rule-mode", "disabled"}, {&u.ruleArmed, "rule-mode", "armed"},
	} {
		if action.button.Clicked(gtx) {
			u.send(application.Command{Kind: action.kind, Text: action.text, Serial: u.selected, Package: u.packageEditor.Text(), Confirmed: u.ruleConsent.Value})
			if action.text == "armed" {
				u.ruleConsent.Value = false
			}
		}
	}
	if u.independentRecovery.Clicked(gtx) {
		u.send(application.Command{Kind: "rescue-independent", Confirmed: true})
	}
	if u.exitReturn.Clicked(gtx) {
		u.send(application.Command{Kind: "exit-return"})
	}
	if u.exitForce.Clicked(gtx) {
		u.send(application.Command{Kind: "exit-force", Confirmed: true})
	}
	if c := u.snapshot.StoreConfirmation; c != nil && c.Token != u.storeToken {
		u.storeToken = c.Token
		u.storeConsent.Value = false
		u.list.Position = layout.Position{}
	}
	if u.prepareStore.Clicked(gtx) {
		u.send(application.Command{Kind: "prepare-store-disable", Serial: u.selected})
	}
	if u.cancelStore.Clicked(gtx) {
		u.send(application.Command{Kind: "cancel-store"})
	}
	if c := u.snapshot.StoreConfirmation; c != nil && u.confirmStore.Clicked(gtx) {
		u.send(application.Command{Kind: "confirm-store", Text: c.Token, Confirmed: c.Operation != "" || u.storeConsent.Value})
	}
	if u.recoveryPage.Clicked(gtx) {
		u.page = 4
		u.list.Position = layout.Position{}
	}
	for id, button := range u.restoreButtons {
		if button.Clicked(gtx) {
			u.send(application.Command{Kind: "prepare-store-restore", Serial: u.selected, Text: id})
		}
	}
	for id, button := range u.exportButtons {
		if button.Clicked(gtx) {
			u.send(application.Command{Kind: "export-recovery", Text: id})
		}
	}
	if c := u.snapshot.StopConfirmation; c != nil && c.Token != u.stopToken {
		u.stopToken = c.Token
		u.foregroundConsent.Value = false
		u.protectedConsent.Value = false
		u.list.Position = layout.Position{}
	}
	if u.prepareStop.Clicked(gtx) {
		u.send(application.Command{Kind: "prepare-stop", Serial: u.selected, Package: u.packageEditor.Text()})
	}
	if u.cancelStop.Clicked(gtx) {
		u.send(application.Command{Kind: "cancel-stop"})
	}
	if u.confirmStop.Clicked(gtx) && u.snapshot.StopConfirmation != nil {
		u.send(application.Command{Kind: "confirm-stop", Text: u.snapshot.StopConfirmation.Token, Confirmed: true, AllowForeground: u.foregroundConsent.Value, AllowProtected: u.protectedConsent.Value})
	}
	for _, action := range []struct {
		button     *widget.Clickable
		kind, text string
	}{
		{&u.gameStart, "game-start", ""}, {&u.gameEnd, "game-end", ""},
		{&u.gameAd, "game-mark", "ad"}, {&u.gameRestart, "game-mark", "restart"},
		{&u.gameExits, "game-exits", ""},
		{&u.rewardOK, "game-mark", "reward-ok"}, {&u.rewardFailed, "game-mark", "reward-failed"},
		{&u.resetReward, "game-reset-block", ""},
	} {
		if action.button.Clicked(gtx) {
			u.send(application.Command{Kind: action.kind, Text: action.text, Serial: u.selected, Package: u.packageEditor.Text(), Confirmed: true})
		}
	}
	if u.saveAAPT.Clicked(gtx) {
		u.send(application.Command{Kind: "aapt2", Text: u.aapt2.Text()})
	}
	if u.lookupName.Clicked(gtx) {
		u.send(application.Command{Kind: "name", Serial: u.selected, Package: u.packageEditor.Text()})
	}
	if u.lookupPlay.Clicked(gtx) {
		u.send(application.Command{Kind: "play-name", Serial: u.selected, Package: u.packageEditor.Text()})
	}
	if u.playConsent.Clicked(gtx) {
		u.send(application.Command{Kind: "play-consent", Confirmed: !u.snapshot.Settings.PlayConsent})
	}
	if u.clearPlay.Clicked(gtx) {
		u.send(application.Command{Kind: "play-clear"})
	}
	if u.saveAlias.Clicked(gtx) {
		u.send(application.Command{Kind: "alias", Serial: u.selected, Package: u.packageEditor.Text(), Text: u.alias.Text()})
	}
	for pkg, button := range u.appButtons {
		if button.Clicked(gtx) {
			u.packageEditor.SetText(pkg)
			u.send(application.Command{Kind: "name", Serial: u.selected, Package: pkg})
		}
	}
	for i := range u.nav {
		if u.nav[i].Clicked(gtx) {
			u.page = i
			u.list.Position = layout.Position{}
		}
	}
	if u.scan.Clicked(gtx) {
		u.send(application.Command{Kind: "scan"})
	}
	if u.emergency.Clicked(gtx) {
		u.Service.Emergency()
	}
	if u.themeButton.Clicked(gtx) {
		u.send(application.Command{Kind: "theme"})
	}
	if u.saveADB.Clicked(gtx) {
		u.send(application.Command{Kind: "adb", Text: u.adb.Text()})
	}
	if u.connect.Clicked(gtx) {
		u.send(application.Command{Kind: "connect", Text: u.endpoint.Text()})
	}
	if u.pair.Clicked(gtx) {
		u.send(application.Command{Kind: "pair", Text: u.pairing.Text()})
		u.pairing.SetText("")
	}
	for serial, button := range u.deviceButtons {
		if button.Clicked(gtx) {
			u.selected = serial
		}
	}
	for serial, button := range u.monitorButtons {
		if button.Clicked(gtx) {
			u.selected = serial
			u.send(application.Command{Kind: "monitor", Serial: serial})
		}
	}
	for key, button := range u.forgetButtons {
		if button.Clicked(gtx) {
			u.send(application.Command{Kind: "forget-monitor", Text: key})
		}
	}
	if u.track.Clicked(gtx) {
		u.send(application.Command{Kind: "track", Serial: u.selected, Package: u.packageEditor.Text()})
	}
	if u.protect.Clicked(gtx) {
		u.send(application.Command{Kind: "protect", Serial: u.selected, Package: u.packageEditor.Text()})
	}
	if u.history.Clicked(gtx) {
		u.send(application.Command{Kind: "history", Serial: u.selected, Package: u.historyPackages.Text(), Text: u.historyRange.Text()})
	}
	if u.events.Clicked(gtx) {
		u.queryEvents()
	}
	if u.eventNext.Clicked(gtx) {
		u.send(application.Command{Kind: "events-next"})
	}
	for id, b := range u.eventButtons {
		if b.Clicked(gtx) {
			if u.eventExpanded == id {
				u.eventExpanded = 0
			} else {
				u.eventExpanded = id
			}
		}
	}
}
func (u *Window) layout(gtx layout.Context) layout.Dimensions {
	if u.snapshot.Settings.Dark {
		u.theme.Palette.Bg = color.NRGBA{R: 28, G: 30, B: 36, A: 255}
		u.theme.Palette.Fg = color.NRGBA{R: 235, G: 237, B: 242, A: 255}
	} else {
		u.theme.Palette.Bg = color.NRGBA{R: 248, G: 249, B: 252, A: 255}
		u.theme.Palette.Fg = color.NRGBA{R: 32, G: 36, B: 44, A: 255}
	}
	u.theme.Palette.ContrastBg = color.NRGBA{R: 91, G: 82, B: 183, A: 255}
	paint.Fill(gtx.Ops, u.theme.Palette.Bg)
	return layout.UniformInset(unit.Dp(16)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Spacing: layout.SpaceBetween, Alignment: layout.Middle}.Layout(gtx, layout.Rigid(material.H6(u.theme, "Go ADB UI").Layout), layout.Rigid(material.Button(u.theme, &u.themeButton, "淺色／深色").Layout), layout.Rigid(material.Button(u.theme, &u.emergency, "緊急停用").Layout))
			}),
			layout.Rigid(u.text("開發整合中｜自動停止須明確啟用；完整驗收尚未完成。")),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.snapshot.DatabaseError == "" {
					return layout.Dimensions{}
				}
				return u.text("資料庫救援模式：禁止新副作用，原資料不覆寫；詳情見內容區。")(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(u.snapshot.Pending) == 0 {
					return layout.Dimensions{}
				}
				return material.Button(u.theme, &u.recoveryPage, fmt.Sprintf("警告：%d 筆商店復原未結案，前往核對", len(u.snapshot.Pending))).Layout(gtx)
			}),
			layout.Rigid(u.text("目前裝置："+u.selected)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(unit.Dp(190))
						gtx.Constraints.Max.X = gtx.Constraints.Min.X
						return material.List(u.theme, &u.sideList).Layout(gtx, len(pages), func(gtx layout.Context, i int) layout.Dimensions {
							return layout.Inset{Bottom: unit.Dp(8), Right: unit.Dp(12)}.Layout(gtx, material.Button(u.theme, &u.nav[i], pages[i]).Layout)
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						rows := u.rows()
						return material.List(u.theme, &u.list).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
							return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(6), Left: unit.Dp(12), Right: unit.Dp(8)}.Layout(gtx, rows[i])
						})
					}),
				)
			}),
		)
	})
}
func (u *Window) text(s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Body1(u.theme, s)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
}
func (u *Window) editor(e *widget.Editor, hint string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return widget.Border{Color: color.NRGBA{R: 135, G: 137, B: 150, A: 255}, Width: unit.Dp(1), CornerRadius: unit.Dp(4)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(unit.Dp(8)).Layout(gtx, material.Editor(u.theme, e, hint).Layout)
		})
	}
}
func mib(v int64) string { return fmt.Sprintf("%.1f MiB", float64(v)/(1<<20)) }
func optionalMiB(v *int64) string {
	if v == nil {
		return "不可取得"
	}
	return mib(*v)
}
func (u *Window) rows() []layout.Widget {
	rows := []layout.Widget{material.H5(u.theme, pages[u.page]).Layout}
	if c := u.snapshot.Closing; c != nil {
		rows = append(rows, u.text(c.Message))
		if c.Phase == "blocked" {
			rows = append(rows, material.Button(u.theme, &u.exitReturn, "返回程式處理復原").Layout, material.Button(u.theme, &u.exitForce, "我了解尚未復原，仍要離開").Layout)
		}
		return rows
	}
	rows = append(rows, u.text(u.snapshot.Message+u.localMessage))
	if u.snapshot.SettingsError != "" {
		rows = append(rows, u.text(u.snapshot.SettingsError+"\n已撤銷副作用授權與自動重連；唯讀監測及精確商店復原仍可使用。修復後重新保存設定不會解除急停，請處理待復原項目後重新啟動。"))
	}
	if u.snapshot.DatabaseError != "" {
		rows = append(rows, u.text(u.snapshot.DatabaseError+"\n歷史不寫入；禁止停止及新增商店停用。可信獨立紀錄須重新確認才能精確復原；原資料不覆寫。"))
	}
	if c := u.snapshot.StopConfirmation; c != nil {
		rows = append(rows, u.text(fmt.Sprintf("停止確認：%s／%s\n裝置 %s　使用者 %d　連線 %s\n可能中斷通知、下載、播放及遺失未儲存資料。%s 前有效；切換頁面不會改變此目標。Escape 可取消。", c.Name, c.Package, c.Serial, c.User, c.Session, c.Expires.Local().Format("15:04:05"))))
		if c.Foreground {
			rows = append(rows, material.CheckBox(u.theme, &u.foregroundConsent, "我了解這是前景 App，仍要停止").Layout)
		}
		if c.Protected {
			rows = append(rows, material.CheckBox(u.theme, &u.protectedConsent, "我了解這是受保護遊戲，本次仍要停止；保護名單不會刪除").Layout)
		}
		rows = append(rows, material.Button(u.theme, &u.cancelStop, "取消停止").Layout, material.Button(u.theme, &u.confirmStop, "確認停止上述 App").Layout)
	}
	if p := u.snapshot.WirelessConfirmation; p != nil {
		rows = append(rows, u.text(fmt.Sprintf("USB 轉 TCP/IP 當次確認：裝置 %s／使用者 %d／連線 %s／埠 %d。%s 前有效。", p.Serial, p.User, p.Session, p.Port, p.Expires.Local().Format("15:04:05"))), u.text("Android 8～10 的 TCP/IP 偵錯不是 Android 11 無線配對，連線內容可能未加密；僅可在可信任私人網路使用。切換會重啟裝置端偵錯連線並撤銷本工具授權，不保證連線成功。結果未知不重送；請重新掃描並手動輸入手機 IP:埠，使用後關閉手機偵錯或重新開機。"), material.CheckBox(u.theme, &u.wirelessConsent, "我了解網路與斷線風險，同意僅本次切換").Layout, material.Button(u.theme, &u.wirelessCancel, "取消 TCP/IP 切換").Layout, material.Button(u.theme, &u.wirelessConfirm, "確認上述 USB 裝置切換 TCP/IP").Layout)
	}
	var current application.View
	for _, v := range u.snapshot.Devices {
		if v.Serial == u.selected {
			current = v
		}
	}
	if c := u.snapshot.StoreConfirmation; c != nil {
		rows = append(rows, u.text(fmt.Sprintf("商店操作確認｜裝置 %s／使用者 %d\n遊戲 %s\n固定套件 com.android.vending；原始 enabled=%d\n%s 前有效；變更裝置或頁面不會改變此目標。", c.Serial, c.User, c.Game, c.Original, c.Expires.Local().Format("15:04:05"))))
		if c.Operation == "" {
			rows = append(rows, u.text("暫停會影響此使用者所有 App 的商店、更新、內購、授權及廣告領獎，也可能改跳瀏覽器。不能保證阻擋跳轉、保活或補發獎勵。正常結束本次工作階段時會嘗試還原；斷線、當機或電腦關機無法保證還原。"), material.CheckBox(u.theme, &u.storeConsent, "我了解風險，同意本次遊戲暫停商店及正常結束時精確還原").Layout)
		} else {
			rows = append(rows, u.text("只核對並還原上列原始值；不會再次停用商店。有外部變更或安裝身分不符時不覆寫。"))
		}
		rows = append(rows, material.Button(u.theme, &u.cancelStore, "取消商店操作").Layout, material.Button(u.theme, &u.confirmStore, "確認上述固定目標及風險").Layout)
	}
	switch u.page {
	case 0:
		rows = append(rows, u.text("記憶選擇僅在核對手機／使用者後恢復唯讀監測；不恢復自動停止、root 或商店停用授權。睡眠、變更 ADB 或參數後須手動重新開始。"))
		if u.forgetButtons == nil {
			u.forgetButtons = map[string]*widget.Clickable{}
		}
		for _, key := range u.snapshot.Settings.Devices {
			if u.forgetButtons[key] == nil {
				u.forgetButtons[key] = &widget.Clickable{}
			}
			rows = append(rows, material.Button(u.theme, u.forgetButtons[key], "移除記憶選擇並停止監測："+key).Layout)
		}
		rows = append(rows, material.Button(u.theme, &u.scan, "重新偵測裝置").Layout, u.text("USB 請先授權。最多四台；選取裝置只改變查看範圍，監測另行開始／停止。不執行 kill-server。"))
		for _, v := range u.snapshot.Devices {
			v := v
			button := u.deviceButtons[v.Serial]
			if button == nil {
				button = &widget.Clickable{}
				u.deviceButtons[v.Serial] = button
			}
			label := v.Model + "　" + v.Serial + "　" + v.State
			if v.Selected {
				label += "　監測中"
			}
			if v.AliasOf != "" {
				label += "　同一手機的另一連線 → " + v.AliasOf
			}
			rows = append(rows, material.Button(u.theme, button, label).Layout)
			if u.monitorButtons[v.Serial] == nil {
				u.monitorButtons[v.Serial] = &widget.Clickable{}
			}
			monitorLabel := "開始唯讀監測"
			if v.Selected {
				monitorLabel = "停止此裝置監測及授權"
			}
			rows = append(rows, material.Button(u.theme, u.monitorButtons[v.Serial], monitorLabel).Layout)
			rows = append(rows,
				u.text(timingText("總覽", time.Duration(u.snapshot.Settings.OverviewSeconds)*time.Second, v.OverviewTiming)),
				u.text(timingText("App", time.Duration(u.snapshot.Settings.AppSeconds)*time.Second, v.AppTiming)),
				u.text(timingText("排行", time.Duration(u.snapshot.Settings.RankingSeconds)*time.Second, v.RankingTiming)))
			if v.At.IsZero() {
				rows = append(rows, u.text("尚無有效資料　"+v.Error))
				continue
			}
			value := "不可取得"
			if v.Overview.Available != nil {
				value = mib(*v.Overview.Available)
			}
			rows = append(rows, u.text("總 RAM："+mib(v.Overview.Total)+"　可用："+value+"\n最後完成："+v.At.Local().Format("15:04:05")+"　"+v.Error))
			rows = append(rows, u.text(freshness(time.Now(), v.Started, time.Duration(u.snapshot.Settings.OverviewSeconds)*time.Second, v.Selected, v.Error == "")))
		}
	case 1:
		rows = append(rows, u.text("App PSS 排行：核對目前使用者、UID、套件清單及 PID 開始時間；共用 UID 只計一次，未知不猜測。不等於全機已用 RAM，亦不是自動規則資料。"),
			u.text(timingText("排行", time.Duration(u.snapshot.Settings.RankingSeconds)*time.Second, current.RankingTiming)),
			u.text(freshness(time.Now(), current.RankingStarted, time.Duration(u.snapshot.Settings.RankingSeconds)*time.Second, current.Selected, current.RankingError == "")+"　"+current.RankingError))
		rows = append(rows, u.rankingRows(current)...)
		rows = append(rows, u.text("已安裝 App 選擇器：含未執行項目；點選填入追蹤／遊戲套件欄位並按需查名稱。"), u.editor(&u.search, "搜尋名稱或套件"))
		count := 0
		for _, p := range current.Installed {
			n := current.Names[p.Package]
			n.Package = p.Package
			alias := u.snapshot.Settings.Aliases[fmt.Sprintf("%s/%d/%s", current.Identity.ID, current.Identity.User, p.Package)]
			label := n.Display(alias) + "　" + p.Package
			if !strings.Contains(strings.ToLower(label), strings.ToLower(u.search.Text())) {
				continue
			}
			count++
			if count > 100 {
				rows = append(rows, u.text("僅列前 100 項，請縮小搜尋條件"))
				break
			}
			button := u.appButtons[p.Package]
			if button == nil {
				button = &widget.Clickable{}
				u.appButtons[p.Package] = button
			}
			rows = append(rows, u.visibleName(current, p.Package, material.Button(u.theme, button, label).Layout))
		}
	case 2:
		rows = append(rows, u.text("選用 root 補充只讀指定 App 的 RSS／換出及 zRAM0；每台至少間隔 60 秒。可能觸發手機 su 提示，不執行 adb root、不修改提權或回收設定，結果不作自動停止依據。"), material.CheckBox(u.theme, &u.rootConsent, "同意本次 root 唯讀查詢；手機端可能另需授權").Layout, material.Button(u.theme, &u.rootMemory, "只查一次目前套件的 root 補充").Layout)
		if r := current.Root; r != nil {
			rows = append(rows, u.text(r.At.Local().Format("15:04:05")+"　"+r.Package+"　root "+r.Status+"　"+r.Detail))
			for _, p := range r.Processes {
				rows = append(rows, u.text(fmt.Sprintf("PID %d　RSS %s　換出 %s", p.PID, optionalMiB(p.RSS), optionalMiB(p.Swap))))
			}
			rows = append(rows, u.text("zRAM0 原始 "+optionalMiB(r.ZRAMOriginal)+"／壓縮 "+optionalMiB(r.ZRAMCompressed)+"／實占 "+optionalMiB(r.ZRAMUsed)))
		}
		rows = append(rows, material.Button(u.theme, &u.prepareStop, "核對目前套件並準備手動停止").Layout)
		rows = append(rows, u.editor(&u.packageEditor, "操作套件名稱，例如 org.example.game"), material.Button(u.theme, &u.track, "切換指定 App 追蹤名單").Layout, u.text(fmt.Sprintf("指定 App 約每 %d 秒核對使用者／UID／套件及程序開始時間；權限不足或未執行保留缺值。保護名單與規則依賴也會採樣。", u.snapshot.Settings.AppSeconds)), u.editor(&u.historyPackages, "歷史比較：最多 8 個套件，以逗號分隔；留白查裝置可用 RAM"), u.editor(&u.historyRange, "歷史範圍：1h、6h、24h、168h 或其他 1m 至 720h"), material.Button(u.theme, &u.history, "查詢歷史比較").Layout)
		rows = append(rows, material.Button(u.theme, &u.lookupName, "從手機 APK 查名稱").Layout, u.editor(&u.alias, "自訂別名；留白可清除"), material.Button(u.theme, &u.saveAlias, "保存目前套件別名").Layout, material.Button(u.theme, &u.lookupPlay, "只查目前套件的 Google Play 名稱").Layout)
		if n, ok := current.Names[u.packageEditor.Text()]; ok {
			rows = append(rows, u.text("本機名稱："+n.Local+"　來源："+n.Source+"\n商店名稱："+n.Play+"　"+n.Detail))
		}
		for _, r := range current.Apps {
			value := "缺值"
			if r.PSS != nil {
				value = mib(*r.PSS)
			}
			rows = append(rows, u.text(r.Package+"　"+value+"　"+r.Status+"　"+r.Detail),
				u.text(freshness(time.Now(), r.Started, time.Duration(u.snapshot.Settings.AppSeconds)*time.Second, current.Selected, r.Status == "valid" && r.PSS != nil)))
		}
		rows = append(rows, u.historyRows(current)...)
	case 3:
		rules := u.snapshot.Settings.Rules[fmt.Sprintf("%s/%d", current.Identity.ID, current.Identity.User)]
		p := u.snapshot.Settings.Safety
		rows = append(rows, u.text("模式："+current.AutomationMode+"　"+current.AutomationReason),
			u.text("預設觀察、允許清單空白。只處理目前使用者的安全背景 App；前景未知、共用 UID、系統元件及受保護遊戲不停止。變更規則會解除啟用，重開或重連也不恢復授權。"),
			u.editor(&u.packageEditor, "規則套件名稱"), material.Button(u.theme, &u.ruleAllow, "核對並切換目前套件的自動停止允許清單").Layout,
			u.editor(&u.threshold, "App PSS 門檻，單位 MiB；0 移除，不會預設套用 512"), material.Button(u.theme, &u.ruleThreshold, "保存目前套件 PSS 門檻並回到觀察").Layout,
			u.text(fmt.Sprintf("低 RAM 規則：%t；可用低於 %d%%，恢復 %d%%。持續 %d 秒且至少 %d 筆有效樣本；同 App %d 秒、裝置間隔 %d 秒、任意 %d 秒最多 %d 次。", rules.Low, p.LowPercent, p.RecoverPercent, p.SustainSeconds, p.MinSamples, p.CooldownSeconds, p.IntervalSeconds, p.WindowSeconds, p.MaxAttempts)),
			material.Button(u.theme, &u.ruleLow, "切換低 RAM 規則並回到觀察").Layout,
			material.CheckBox(u.theme, &u.ruleConsent, "我了解可能中斷通知、下載、播放或遺失未儲存資料，同意本次連線依允許清單自動停止").Layout,
			material.Button(u.theme, &u.ruleArmed, "明確啟用本次連線的自動停止").Layout, material.Button(u.theme, &u.ruleObserve, "只觀察，不執行").Layout, material.Button(u.theme, &u.ruleDisabled, "停用規則判斷").Layout)
		for _, p := range rules.Allowed {
			rows = append(rows, u.text("允許："+p))
		}
		for p, n := range rules.Thresholds {
			rows = append(rows, u.text("PSS 門檻："+p+"　"+mib(n)))
		}
		rows = append(rows, u.eventRows()...)
	case 4:
		rows = append(rows, material.Button(u.theme, &u.preparation, "預覽遊戲準備候選；不會立即停止").Layout, u.text("僅允許清單、可靠新鮮採樣及安全背景套件；逐一確認，與自動停止共用冷卻及限次。預覽約 30 秒後失效。"))
		for _, p := range current.Preparation {
			rows = append(rows, u.text(p.Package+"　"+mib(p.PSS)+"　"+p.Detail))
			if p.Install != "" && p.Detail == "" {
				if u.prepButtons[p.Package] == nil {
					u.prepButtons[p.Package] = &widget.Clickable{}
				}
				rows = append(rows, material.Button(u.theme, u.prepButtons[p.Package], "核對並準備逐次確認："+p.Package).Layout)
			}
		}
		if u.snapshot.DatabaseError != "" {
			rows = append(rows, u.text("資料庫故障時，僅能依完整可信的獨立檔案復原；切換不會修改或修復原資料庫，也不會立即操作手機。"), material.Button(u.theme, &u.independentRecovery, "重新檢查並改用獨立紀錄；之後逐筆確認復原").Layout)
		}
		rows = append(rows, u.text("保護只防本工具誤停，不保證 Android 不回收。商店暫停預設關閉，每次遊戲需獨立確認；開始不會啟動手機遊戲，結束也不會停止遊戲。"), u.editor(&u.packageEditor, "遊戲套件名稱"), material.Button(u.theme, &u.protect, "切換遊戲保護名單").Layout, material.Button(u.theme, &u.prepareStore, "核對商店狀態，準備本次遊戲的暫停確認").Layout)
		rows = append(rows, material.Button(u.theme, &u.gameStart, "開始目前套件的遊戲工作階段並保護").Layout, material.Button(u.theme, &u.gameEnd, "結束遊戲工作階段；保留保護名單").Layout,
			material.Button(u.theme, &u.gameExits, "按能力查詢目前遊戲的 Android 歷史退出原因").Layout,
			u.text("進行中會盡力觀察前景與程序開始時間；可能錯過短暫切換，不把子程序變動直接當作遊戲重啟。退出紀錄可能早於本次遊戲，不能單憑 PID 或低 RAM 認定廣告重啟原因。"),
			material.Button(u.theme, &u.gameAd, "標記：剛看廣告").Layout, material.Button(u.theme, &u.gameRestart, "標記：遊戲重新載入").Layout,
			material.Button(u.theme, &u.rewardOK, "標記：正常領獎").Layout, material.Button(u.theme, &u.rewardFailed, "回報領獎異常，停用此遊戲後續商店阻擋").Layout,
			u.text("異常紀錄會跨重啟保留；回報不等於確認原因，也不保證補發獎勵。結束工作階段後，才可明確重設。重設不會自動啟用商店阻擋。"), material.Button(u.theme, &u.resetReward, "我了解風險：重設目前遊戲的領獎異常限制").Layout)
		for _, g := range u.snapshot.Games {
			if g.Device != current.Identity.ID || g.User != current.Identity.User {
				continue
			}
			if g.Current != nil {
				c := g.Current
				rows = append(rows, u.text(fmt.Sprintf("遊戲 %s　%s　開始 %s", c.Package, c.Status, c.Started.Local().Format("01-02 15:04:05"))))
				for i := len(c.Markers) - 1; i >= 0 && i >= len(c.Markers)-100; i-- {
					m := c.Markers[i]
					rows = append(rows, u.text(m.At.Local().Format("15:04:05")+"　"+m.Kind+"　"+m.Detail))
				}
			}
			for pkg, b := range g.Blocks {
				rows = append(rows, u.text("商店阻擋已停用："+pkg+"　"+b.Reason))
			}
		}
		if len(u.snapshot.Pending) > 0 {
			rows = append(rows, u.text("警告：有未結案商店紀錄。請依 docs/RECOVERY.md 核對，不要猜測原始狀態。"))
		}
		for _, p := range u.snapshot.Pending {
			rows = append(rows, u.text(fmt.Sprintf("裝置 %s　使用者 %d　原值 %d　%s", p.Device, p.User, p.Original, p.Status)))
			if u.restoreButtons[p.ID] == nil {
				u.restoreButtons[p.ID] = &widget.Clickable{}
				u.exportButtons[p.ID] = &widget.Clickable{}
			}
			rows = append(rows, material.Button(u.theme, u.restoreButtons[p.ID], "以目前選取裝置核對此筆精確復原").Layout, material.Button(u.theme, u.exportButtons[p.ID], "另存此筆純文字復原摘要").Layout)
		}
	case 5:
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, material.Button(u.theme, &u.settingsTabs[0], "工具與連線").Layout),
				layout.Flexed(1, material.Button(u.theme, &u.settingsTabs[1], "採樣與安全參數").Layout),
				layout.Flexed(1, material.Button(u.theme, &u.settingsTabs[2], "關於與本機診斷").Layout))
		})
		if u.settingsTab == 1 {
			rows = append(rows, u.tuningRows()...)
			break
		}
		if u.settingsTab == 2 {
			rows = append(rows, u.diagnosticRows(current)...)
			break
		}
		rows = append(rows, u.endpointRows()...)
		rows = append(rows, u.text("工具尚未安裝：請依 docs/SETUP.md 官方設定指引安裝既有 ADB／固定 AAPT2，不會自動下載或啟動安裝程式。選檔只填入；另按驗證保存才執行版本查詢。取消不變更原路徑。"), material.Button(u.theme, &u.pickADB, "選取既有 adb.exe，不執行").Layout, material.Button(u.theme, &u.pickAAPT, "選取既有 aapt2.exe，不執行").Layout)
		rows = append(rows, u.text("Android 8～10：先以 USB 授權並開始監測，再核對切換；不可在公共網路使用。"), u.editor(&u.wirelessPort, "TCP/IP 埠，預設 5555"), material.Button(u.theme, &u.wirelessPrepare, "核對 USB 裝置，準備 TCP/IP 當次確認").Layout)
		rows = append(rows, u.text(buildinfo.Label()), u.editor(&u.adb, "adb.exe 完整路徑"), material.Button(u.theme, &u.saveADB, "驗證並保存 ADB 路徑").Layout, u.text("Wi-Fi 僅用於可信任網路；配對埠與連線埠通常不同。"), u.editor(&u.endpoint, "IP:連線埠"), material.Button(u.theme, &u.connect, "手動連線").Layout, u.editor(&u.pairing, "IP:配對埠 六位配對碼"), material.Button(u.theme, &u.pair, "配對並清除輸入").Layout, u.editor(&u.aapt2, "aapt2.exe 完整路徑"), material.Button(u.theme, &u.saveAAPT, "驗證並保存 AAPT2 路徑").Layout, u.text(fmt.Sprintf("APK 目前總傳輸上限 %s／%d 秒；完成或失敗清除本次暫存。不安裝手機程式。\n啟用 Play 查詢後，手動查詢會將單一套件名稱送給 Google；已送請求無法收回。撤回不再派發，既有快取可另行清除。", mib(u.snapshot.Settings.APKBytes), u.snapshot.Settings.APKSeconds)))
		consent := "同意傳送單一套件名稱給 Google"
		if u.snapshot.Settings.PlayConsent {
			consent = "撤回 Google Play 名稱查詢同意"
		}
		rows = append(rows, material.Button(u.theme, &u.playConsent, consent).Layout, material.Button(u.theme, &u.clearPlay, "清除 Play 名稱快取").Layout, u.text(fmt.Sprintf("歷史目前 %d 天／%s 為清理目標，不是硬配額；實際資料位置見本機診斷。", u.snapshot.Settings.RetentionDays, mib(u.snapshot.Settings.HistoryBytes))))
	}
	return rows
}
