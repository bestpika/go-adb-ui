package ui

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/external"
	"github.com/bestpika/go-adb-ui/internal/game"
	"github.com/bestpika/go-adb-ui/internal/memory"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
)

// Fixtures never start Application, touch user data, or execute ADB.
func layoutFixture() *Window {
	u := &Window{theme: material.NewTheme()}
	u.initialize()
	u.snapshot.Settings = config.Default()
	for i, n := range tuningValues(u.snapshot.Settings.Tuning()) {
		u.tuningEditors[i].SetText(strconv.FormatInt(n, 10))
	}
	now := time.Now()
	available := int64(1200 << 20)
	for i := 0; i < 4; i++ {
		serial, id := fmt.Sprintf("fixture-usb-%d", i), fmt.Sprintf("%032x", i+1)
		v := application.View{Opened: true, BrowseStatus: "ready", InstalledAt: now, SystemPackages: map[string]bool{"org.example.browser": true}, Serial: serial, Model: "Nokia 8.1", State: "device", Identity: device.Identity{ID: id, Serial: serial, User: 0, Session: "fixture-session"}, Selected: true, Started: now, At: now, RankingStarted: now, RankingAt: now, Overview: memory.Overview{Total: 4 << 30, Available: &available}, AutomationMode: "observe", Names: map[string]appname.Name{}}
		v.Connection, v.DisabledPackages = "fixture-connection", map[string]bool{}
		for j, pkg := range []string{"org.example.game", "org.example.browser", "org.example.player"} {
			v.Installed = append(v.Installed, device.Installed{Package: pkg})
			v.Names[pkg] = appname.Name{Package: pkg, Imported: []string{"示範遊戲 · Adventure", "瀏覽器", "音樂播放器"}[j]}
			v.AppRanking = append(v.AppRanking, device.RankedApp{Key: pkg, Package: pkg, Status: "valid", PSS: int64(600-j*180) << 20, UID: 10000 + j})
		}
		v.AppRanking = append(v.AppRanking, device.RankedApp{Key: "unknown/42", Status: "unknown", Detail: "無法核對套件歸屬"})
		switch i {
		case 1:
			v.Model, v.State, v.Selected, v.Error, v.At = "離線測試裝置", "offline", false, "連線中斷，資料已過期", time.Time{}
		case 2:
			v.Model, v.State, v.Selected, v.At = "尚未授權", "unauthorized", false, time.Time{}
		case 3:
			v.Model = strings.Repeat("很長的中英遊戲裝置 Android ", 5)
		}
		u.snapshot.Devices = append(u.snapshot.Devices, v)
	}
	u.selected = u.snapshot.Devices[0].Serial
	v := u.current()
	u.snapshot.Settings.Protected[scope(v)] = []string{"org.example.game"}
	u.snapshot.Games = []game.State{{Device: v.Identity.ID, Current: &game.Session{Package: "org.example.game", Status: "active", Started: now.Add(-10 * time.Minute)}}}
	u.snapshot.HistoryPlot = &store.Comparison{Device: v.Identity.ID, From: now.Add(-time.Hour), To: now, Width: 60}
	for j, pkg := range []string{"org.example.game", "org.example.browser"} {
		s := store.Series{Package: pkg, Samples: 58, Missing: 2}
		for i := 0; i < 60; i++ {
			b := store.Bucket{Index: i, Session: "fixture-session", Count: 1, Min: int64(240+j*100+i%9*12) << 20}
			b.Max, b.First, b.Last = b.Min+(24<<20), b.Min, b.Min+(12<<20)
			if i == 20 || i == 21 {
				b.Count, b.Missing, b.Break = 0, 1, true
			}
			s.Buckets = append(s.Buckets, b)
		}
		u.snapshot.HistoryPlot.Series = append(u.snapshot.HistoryPlot.Series, s)
	}
	u.snapshot.HistoryPlot.Markers = []store.ChartMarker{{ID: "fixture-mark", Source: "game", Kind: "ad", At: now.Add(-30 * time.Minute), Package: "org.example.game", Detail: "人工標記：剛看廣告，不代表已判定重啟原因"}}
	user := v.Identity.User
	u.snapshot.EventPage = &store.EventPage{Filter: store.EventFilter{Device: v.Identity.ID, User: &user, From: now.Add(-time.Hour), To: now}, Events: []store.Event{{ID: 42, At: now, Device: v.Identity.ID, User: user, Package: "org.example.browser", Kind: "force-stop", Result: "unknown", Detail: "測試用證據：讀回逾時，保留結果未知，不宣稱成功。"}}}
	u.historyPackages.SetText("org.example.game, org.example.browser")
	return u
}

func frameLayout(u *Window, r *input.Router, ops *op.Ops, size image.Point, scale float32) layout.Dimensions {
	ops.Reset()
	gtx := layout.Context{Ops: ops, Source: r.Source(), Constraints: layout.Exact(size), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Now: time.Now()}
	u.update(gtx)
	d := u.layout(gtx)
	r.Frame(ops)
	return d
}

func TestLayoutMatrix(t *testing.T) {
	for _, size := range []image.Point{image.Pt(850, 600), image.Pt(1200, 780), image.Pt(1920, 1080)} {
		for _, scale := range []float32{1, 1.25, 1.5, 2} {
			for _, dark := range []bool{false, true} {
				for page := homePage; page < len(pages); page++ {
					u := layoutFixture()
					fixtureRoute(u, page)
					u.snapshot.Settings.Dark = dark
					var ops op.Ops
					var r input.Router
					for range 2 {
						if d := frameLayout(u, &r, &ops, size, scale); d.Size.X > size.X || d.Size.Y > size.Y {
							t.Fatalf("頁 %d 尺寸 %v 比例 %v 超出 %v", page, size, scale, d.Size)
						}
					}
				}
			}
		}
	}
}

func fixtureRoute(u *Window, page int) {
	if page >= 0 && page < 5 || page == appsPage || page == storePage || page == externalPage || page == playStorePage {
		serial := u.snapshot.Devices[0].Serial
		u.deviceTabs[serial] = u.deviceUI
		u.tabOrder = []string{serial}
		u.activeTab = serial
	} else if page == homePage {
		u.selected = ""
	}
	u.page = page
}

type recordingActions struct {
	commands  []application.Command
	emergency int
	accept    bool
}

func (s *recordingActions) Send(c application.Command) bool {
	s.commands = append(s.commands, c)
	return s.accept
}
func (s *recordingActions) Emergency()       { s.emergency++ }
func (*recordingActions) CancelMaintenance() {}

func TestConfirmationSafetyAndGlobalActions(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	u.snapshot.StopConfirmation = &application.StopConfirmation{Token: "fixed-one", Serial: u.selected, Package: "org.example.game", Foreground: true, Protected: true, Expires: time.Now().Add(time.Minute)}
	u.snapshot.StoreConfirmation = &application.StoreConfirmation{Token: "fixed-two", Expires: time.Now().Add(time.Minute)}
	var r input.Router
	var ops op.Ops
	size := image.Pt(850, 600)
	frame := func() { frameLayout(u, &r, &ops, size, 1.25) }
	frame()
	if !r.Source().Focused(&u.cancelStop) {
		t.Fatal("確認預設必須聚焦取消")
	}
	u.confirmStop.Click()
	frame()
	if len(s.commands) != 0 {
		t.Fatal("第一次確定不得送出")
	}
	u.confirmStop.Click()
	frame()
	u.confirmStop.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Text != "fixed-one" || !s.commands[0].AllowProtected {
		t.Fatal(s.commands)
	}
	u.emergency.Click()
	frame()
	if s.emergency != 1 {
		t.Fatal("確認期間急停不可被擋住")
	}
	u.snapshot.StopConfirmation.Token = "new-token"
	frame()
	if !u.confirmGesture.first.IsZero() || u.confirmationSent != "" {
		t.Fatal("新 token 不得沿用同意或送出狀態")
	}
	u.snapshot.StopConfirmation.Expires = time.Now().Add(-time.Second)
	if u.confirmationAllowed() {
		t.Fatal("過期確認不可用")
	}
	u.recoveryPage.Click()
	frame()
	if u.page != 4 || len(s.commands) != 3 || s.commands[1].Kind != "cancel-stop" || s.commands[2].Kind != "cancel-store" {
		t.Fatal("復原入口應先取消所有未決確認", s.commands)
	}
	u.snapshot.StopConfirmation, u.snapshot.StoreConfirmation = nil, nil
	frame()
	if !r.Source().Focused(&u.homeButton) {
		t.Fatal("離開確認需恢復至可見的安全焦點")
	}
}

func TestPickerTargetsAndDeviceDrafts(t *testing.T) {
	u := layoutFixture()
	var ops op.Ops
	gtx := layout.Context{Ops: &ops}
	u.packageEditor.SetText("org.example.tracked")
	u.openAppPicker(pickRule, &u.appPicker)
	u.picker.selected = cloneSelection([]string{"org.example.rule"})
	u.closeAppPicker(gtx, true)
	u.openAppPicker(pickGame, &u.appPicker)
	u.picker.selected = cloneSelection([]string{"org.example.game"})
	u.closeAppPicker(gtx, true)
	if u.rulePackage.Text() != "org.example.rule" || u.gamePackage.Text() != "org.example.game" || u.packageEditor.Text() != "org.example.tracked" {
		t.Fatal("不同任務的 App 目標不可互相覆寫")
	}
	u.historyPackages.SetText("")
	u.openAppPicker(pickComparison, &u.appPicker)
	for i := range 9 {
		u.picker.selected[fmt.Sprintf("org.example.app%d", i)] = &widget.Bool{Value: true}
	}
	u.closeAppPicker(gtx, true)
	if u.historyPackages.Text() != "" || u.picker.message == "" || !u.pickerOpen {
		t.Fatal("比較上限須明示")
	}
	delete(u.picker.selected, "org.example.app0")
	u.closeAppPicker(gtx, true)
	if len(comparisonPackages(u.historyPackages.Text())) != 8 {
		t.Fatal("比較項目不可移除")
	}
	u.selectDevice(u.snapshot.Devices[1].Serial)
	if u.packageEditor.Text() != "" || u.rulePackage.Text() != "" || u.gamePackage.Text() != "" || u.historyPackages.Text() != "" {
		t.Fatal("切換裝置須清除套件草稿")
	}
	u.devicesOpen = true
	u.selectDevice(u.selected)
	if u.devicesOpen {
		t.Fatal("選擇同一裝置仍須返回內容")
	}
	u.devicesOpen = true
	u.navigate(4)
	if u.devicesOpen {
		t.Fatal("復原頁不能被裝置選單遮住")
	}
}

func TestConfirmationQueueAndBackgroundIsolation(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{}
	u.Service = s
	u.snapshot.WirelessConfirmation = &application.WirelessConfirmation{Token: "wireless", Expires: time.Now().Add(time.Minute)}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25) }
	frame()
	u.scan.Click()
	u.gameStart.Click()
	u.wirelessConfirm.Click()
	frame()
	u.wirelessConfirm.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "confirm-wireless" || u.confirmationSent != "" || u.localMessage == "" {
		t.Fatal("佇列拒絕須保留錯誤與重試能力，背景操作不得派發", s.commands)
	}
	s.accept = true
	u.wirelessConfirm.Click()
	frame()
	u.wirelessConfirm.Click()
	frame()
	if len(s.commands) != 2 || u.confirmationSent != "wireless/wireless" {
		t.Fatal("同一目標未接受時應可重試", s.commands)
	}
}

func TestSettingsDraftDoesNotApplyUntilAccepted(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	before := u.snapshot.Settings.Tuning()
	u.tuningEditors[0].SetText("4")
	u.submitTuning()
	if len(s.commands) != 0 || u.localMessage == "" || u.snapshot.Settings.Tuning() != before {
		t.Fatal("無效草稿不可提交或看似已套用")
	}
	u.tuningEditors[0].SetText(" 15 ")
	u.submitTuning()
	if len(s.commands) != 1 || s.commands[0].Kind != "settings" || !s.commands[0].Confirmed || u.snapshot.Settings.Tuning() != before {
		t.Fatal("有效草稿只送意圖，已保存參數須等待服務快照", s.commands)
	}
}

func TestConfirmationHeaderPointerAndEscape(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	u.snapshot.StopConfirmation = &application.StopConfirmation{Token: "pointer", Name: strings.Repeat("長名稱", 200), Package: "org.example.game", Expires: time.Now().Add(time.Minute)}
	u.snapshot.Pending = []playstore.Operation{{ID: "pending"}}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25) }
	click := func(label string) {
		bounds, ok := boundedSemanticLabels(r.AppendSemantics(nil), image.Rect(0, 0, 850, 600))[label]
		if !ok || bounds.Empty() || !bounds.In(image.Rect(0, 0, 850, 600)) {
			t.Fatalf("安全入口必須完整可見：%q %v", label, bounds)
		}
		p := bounds.Min.Add(bounds.Size().Div(2))
		r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(p.X), float32(p.Y))}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))})
		frame()
	}
	frame()
	click("緊急停用")
	if s.emergency != 1 {
		t.Fatal("長確認下，實際急停按鈕不可被遮擋")
	}
	click("待處理 1")
	if len(s.commands) != 1 || s.commands[0].Kind != "cancel-stop" || u.page != 4 {
		t.Fatal("長確認下復原入口不可被遮擋", s.commands)
	}
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	if len(s.commands) != 2 || s.commands[1].Kind != "cancel-stop" {
		t.Fatal("Escape 必須只取消，不確認", s.commands)
	}
}

func TestChartReadoutAndKeyboard(t *testing.T) {
	u := layoutFixture()
	p := u.snapshot.HistoryPlot
	u.historyRows(u.current())
	u.chartSelected, u.chartIndex = true, 20
	if s := u.chartReading(p); !strings.Contains(s, "不補零") || !strings.Contains(s, "區間") {
		t.Fatal(s)
	}
	u.chartIndex = 5
	if s := u.chartReading(p); !strings.Contains(s, "有效 1 筆") || !strings.Contains(s, "MiB") {
		t.Fatal(s)
	}
	var ops op.Ops
	var r input.Router
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(600, 300)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
		u.comparisonChart(p)(gtx)
		r.Frame(&ops)
	}
	frame()
	r.Source().Execute(key.FocusCmd{Tag: &u.chartInput})
	frame()
	r.Queue(key.Event{Name: key.NameEnd, State: key.Press})
	frame()
	if u.chartIndex != p.Width-1 {
		t.Fatal("圖表 End 導覽失敗", u.chartIndex)
	}
	r.Queue(key.Event{Name: key.NameHome, State: key.Press})
	frame()
	if u.chartIndex != 0 {
		t.Fatal("圖表 Home 導覽失敗")
	}
	r.Queue(pointer.Event{Kind: pointer.Move, Position: f32.Pt(320, 100)})
	frame()
	if u.chartIndex < 1 || u.chartIndex >= p.Width {
		t.Fatal("圖表滑鼠讀值失敗", u.chartIndex)
	}
}

// Opt in to actual GPU screenshots. A requested render must fail, not silently
// pass, if a GPU backend is unavailable. No runtime or driver is installed.
func TestLayoutScreenshots(t *testing.T) {
	dir := os.Getenv("GO_ADB_UI_SCREENSHOTS")
	if dir == "" {
		t.Skip("設定 GO_ADB_UI_SCREENSHOTS 才輸出隔離介面截圖")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		for _, size := range []image.Point{image.Pt(850, 600), image.Pt(1920, 1000)} {
			w, err := headless.NewWindow(size.X, size.Y)
			if err != nil {
				t.Fatal(err)
			}
			func() {
				defer w.Release()
				for view := 0; view < 68; view++ {
					u := layoutFixture()
					u.snapshot.Settings.Dark = dark
					u.page = view
					if view > 5 {
						u.page = 5
					}
					switch view {
					case 6:
						u.page = 7
					case 7:
						u.page = 8
					case 8:
						u.page, u.ruleTab = 3, 1
					case 9:
						u.page = 2
					case 10:
						u.snapshot.StopConfirmation = &application.StopConfirmation{Token: "fixture", Name: strings.Repeat("很長的遊戲名稱", 15), Serial: u.selected, Package: "org.example.game", Foreground: true, Protected: true, Expires: time.Now().Add(time.Minute)}
					case 11:
						u.snapshot.StoreConfirmation = &application.StoreConfirmation{Token: "fixture", Serial: u.selected, Game: "org.example.game", Expires: time.Now().Add(time.Minute)}
					case 12:
						u.page = 4
						u.snapshot.Pending = []playstore.Operation{{ID: "fixture-pending", Device: u.current().Identity.ID, Status: "unknown", Original: 0}}
					case 13:
						u.page = 7
						u.list.ScrollToEnd = true
					case 14:
						fixtureRoute(u, 4)
						u.openSubfunction("preparation", "遊戲前準備與限制重設", u.current(), "org.example.game", &u.advanced[2])
					case 15:
						u.snapshot.StopConfirmation = &application.StopConfirmation{Token: "fixture", Name: strings.Repeat("很長的遊戲名稱", 15), Serial: u.selected, Package: "org.example.game", Foreground: true, Protected: true, Expires: time.Now().Add(time.Minute)}
					case 16:
						u.page, u.selected, u.snapshot.Devices = homePage, "", nil
						u.snapshot.Games, u.snapshot.HistoryPlot = nil, nil
					case 17:
						u.snapshot.Closing = &application.ClosingState{Phase: "blocked", Message: "未能核對商店原值，請返回程式完成復原。"}
					case 18:
						u.page = 4
						u.snapshot.DatabaseError = "測試用資料庫保存失敗；原檔不覆寫。"
						u.snapshot.SettingsError = "測試用設定保存失敗，已撤銷副作用授權。"
					case 19:
						u.devicesOpen = true
					case 20:
						u.menuOpen = true
					case 23:
						u.adb.SetText(`C:\測試工具\platform-tools\adb.exe`)
						u.importLocalPath.SetText(`C:\測試資料\apps.html`)
						u.endpoint.SetText("192.168.1.2:5555")
					case 24:
						u.page = 6
					case 25:
						u.helpText, u.helpTitle = "一般說明，背景不可操作；全域急停仍可用。", "說明"
					case 26:
						u.helpText, u.helpTitle = iansuiLicense, "芫荽授權原文"
					case 27:
						u.page = 6
						u.toolsRoot.SetText(`C:\中文工具 目錄`)
					case 28:
						u.page = homePage
					case 29, 30, 32, 33:
						u.page = appsPage
						if view == 32 {
							u.snapshot.Devices[0].BrowseStatus = "loading"
						}
						if view == 33 {
							u.snapshot.Devices[0].BrowseStatus = "close-failed"
							u.snapshot.Devices[0].Error = "必要商店復原尚未確認，保留標籤，未中斷 Wi-Fi。"
						}
					case 31:
						u.page = appsPage
						u.snapshot.TabConfirmation = &application.TabConfirmation{Token: "fixture-tab", Serial: "192.0.2.1:5555", Endpoint: "192.0.2.1:5555", Identity: u.current().Identity, Expires: time.Now().Add(time.Minute)}
					case 34:
						u.snapshot.DatabaseError = "資料庫結構錯誤，歷史已停寫。"
						u.snapshot.RebuildConfirmation = &application.RebuildConfirmation{Token: "fixture-rebuild", Expires: time.Now().Add(time.Minute)}
					case 35:
						u.snapshot.Rebuilding = true
						u.snapshot.Message = "正在清除資料庫並建立空白新庫…"
					case 36:
						u.page = appsPage
						u.snapshot.RestartRequired = true
						u.snapshot.Message = "資料庫已清空重建，請重新啟動程式。"
					case 37:
						u.endpoint.SetText("192.0.2.1:37000")
						u.pairing.SetText("123456")
					case 38, 41:
						u.page = storePage
					case 39, 40, 42:
						u.page = externalPage
					case 43:
						u.page = appsPage
					case 44, 45, 46, 49:
						u.page = catalogPage
					case 47:
						u.page = appearancePage
					case 48:
						u.page = githubPage
					}
					fixtureRoute(u, u.page)
					if view == 9 {
						u.openAppPicker(pickComparison, &u.appPicker)
					}
					if view >= 38 && view <= 43 {
						u.controlSelected = cloneSelection([]string{"org.example.game"})
						e := external.Event{At: time.Now(), Received: time.Now(), SourcePackage: "org.example.game", TargetPackage: "org.example.browser", Component: "org.example.browser/.Main", URI: "https://example.invalid/private?token=fixture", SourceUID: 10123, SourceQuality: "explicit_uid", LoggerPID: 424}
						v := u.current()
						u.snapshot.Features.Traces = map[string]application.TraceView{v.Serial: {Status: "running", All: false, Packages: []string{"org.example.game"}, Events: []external.Event{e}}, application.TraceHistoryKey(v.Identity.ID, v.Identity.User): {Status: "history", All: true, Events: []external.Event{e}}}
						u.traceSelected = cloneSelection([]string{"org.example.game"})
						if view == 40 {
							u.traceTab = 1
						}
						if view == 41 {
							u.openAppPicker(pickControl, &u.pickerControl)
						}
						if view == 42 {
							u.traceDetail = &e
						}
						if view == 43 {
							u.installedMinKB.SetText("100")
						}
					}
					if view >= 44 && view <= 46 {
						u.snapshot.Features.Catalog = catalog.Document{Format: 2, Aliases: map[string]string{"org.example.game": "我的遊戲", "org.example.browser": "常用瀏覽器"}, Entries: []catalog.Entry{{ID: "org.example.game", Locale: "zh-TW", Name: "範例遊戲"}, {ID: "org.example.game", Locale: "en", Name: "Example Game"}, {ID: "org.example.browser", Locale: "zh-TW", Name: "範例瀏覽器"}, {ID: "org.example.unset", Locale: "en", Name: "Not Listed"}}}
						if view == 45 {
							u.openAliasDialog("org.example.game", false, &u.catalogAdd)
						}
						if view == 46 {
							delete(u.snapshot.Features.Catalog.Aliases, "org.example.game")
							u.snapshot.Features.Catalog.LegacyAliases = map[string][]string{"org.example.game": {"舊手機名稱", "Old Phone Name"}}
						}
					}
					if view == 30 {
						u.memoryOnly.Value = true
						u.installedMinKB.SetText("450000")
						u.installedUnit.SetText("KB")
						serial := u.snapshot.Devices[3].Serial
						u.deviceTabs[serial] = newDeviceUI(serial)
						u.tabOrder = append(u.tabOrder, serial)
					}
					if view >= 50 {
						fixtureRoute(u, appsPage)
						v := &u.snapshot.Devices[0]
						for i := 0; i < 40; i++ {
							pkg := fmt.Sprintf("org.example.app%02d", i)
							v.Installed = append(v.Installed, device.Installed{Package: pkg})
							v.Names[pkg] = appname.Name{Package: pkg, Imported: fmt.Sprintf("範例 App %02d", i)}
							v.AppRanking = append(v.AppRanking, device.RankedApp{Package: pkg, Status: "valid", PSS: int64(220-i*5) << 20})
						}
						switch view {
						case 51:
							fixtureRoute(u, storePage)
							u.snapshot.Settings.ControlLists[scope(*v)] = []string{"org.example.game", "org.example.player", "org.example.app01"}
							v.DisabledPackages["org.example.player"] = true
						case 52, 57:
							fixtureRoute(u, externalPage)
							u.showHome()
							u.navigate(externalPage)
							u.localMessage = ""
							e := external.Event{At: time.Now(), RecordDevice: v.Identity.ID, RecordUser: 0, RecordID: 10, SourcePackage: "org.example.game", TargetPackage: "org.example.browser", URI: "https://example.invalid/private?token=fixture"}
							u.snapshot.Features.Traces = map[string]application.TraceView{application.TraceHistoryKey("", 0): {Status: "history", All: true, Events: []external.Event{e}}}
							if view == 57 {
								for i := range 40 {
									u.snapshot.Features.Scopes = append(u.snapshot.Features.Scopes, store.LaunchScope{Device: fmt.Sprintf("%032x", i+100), User: i})
								}
							}
						case 54:
							u.openAppPicker(pickControl, &u.pickerControl)
						case 55:
							fixtureRoute(u, playStorePage)
						case 58, 59:
							u.localMessage = ""
							u.importExpanded = true
							u.importSerial = v.Serial
							u.importLocalPath.SetText(`C:\exports\apps.html`)
							u.importDevicePath.SetText("/sdcard/Download/apps.html")
							if view == 59 {
								u.snapshot.Features.Confirmation = &application.FeatureConfirmation{Kind: "name-import", Token: "html-preview", Title: "確認匯入 HTML 名稱與圖示", Expires: time.Now().Add(time.Minute), Lines: []string{"共 2 個 App；新增 2、更新 0、只有套件 ID 1。", "自訂名稱不覆寫；未確認前不保存。"}, ImportPreview: []appname.ImportedEntry{{Package: "org.example.game", Name: "匯入遊戲", Icon: importedTestIcon(t)}, {Package: "org.example.missing", Icon: importedTestIcon(t)}}}
							}
						case 60:
							fixtureRoute(u, 0)
							u.openSubfunction("details", "採樣明細", u.current(), "", &u.homeButton, "完整型號："+v.Model, "總覽採樣：正常 · 5 秒", "排行採樣：部分資料 · 30 秒")
						case 61, 62, 63:
							fixtureRoute(u, 2)
							kind, title := "tracking", "名稱、別名與手動停止"
							if view == 62 {
								kind, title = "root", "選用 root 唯讀補充"
							}
							if view == 63 {
								kind, title = "preparation", "遊戲前準備與限制重設"
								fixtureRoute(u, 4)
							}
							pkg := "org.example.player"
							if view == 63 {
								pkg = "org.example.game"
							}
							u.openSubfunction(kind, title, u.current(), pkg, &u.homeButton)
						case 64, 65:
							fixtureRoute(u, 2)
							u.openSubfunction("details", "事件完整內容", application.View{}, "org.example.player", &u.homeButton, "裝置：record-device／使用者 10／連線：record-session", strings.Repeat("完整原因與決策證據；未知狀態不重送。\n", 80))
						case 66, 67:
							u.showHome()
							u.navigate(6)
							u.localMessage = ""
							if view == 67 {
								u.showSettings(settingsSampling)
							} else {
								u.list.ScrollTo(len(u.ordinaryRows()) - 1)
							}
						}
					}
					var ops op.Ops
					var r input.Router
					scale := float32(1.25)
					if view == 66 {
						scale = 2
					}
					for range 2 {
						frameLayout(u, &r, &ops, size, scale)
					}
					// 先配置觸發控件，確保滑鼠與鍵盤共用真實的浮動選單錨點。
					switch view {
					case 43:
						u.installedUnit.open = true
						u.beginPopup(&u.installedUnit.toggle)
					case 53, 56:
						v := u.current()
						u.openAppDialog(v, "org.example.player", &u.rowActions(v, "org.example.player").more)
						if view == 56 {
							u.appDialog.menu = false
						}
					case 57:
						u.traceScopeOpen = true
						u.beginPopup(&u.traceScopeToggle)
					case 66:
						s := u.actionBars["/adb"]
						if size.X == 850 && (s == nil || len(s.hidden) == 0) {
							t.Fatal("窄窗工具頁未提供次要操作選單")
						}
						if s != nil && len(s.hidden) > 0 {
							u.actionMenu = s
							s.menu.OptionList.Axis = layout.Vertical
							u.beginPopup(&s.toggle)
						}
					}
					if view == 43 || view == 53 || view == 56 || view == 57 || view == 66 {
						frameLayout(u, &r, &ops, size, scale)
						frameLayout(u, &r, &ops, size, scale)
					}
					if view == 21 {
						r.Source().Execute(key.FocusCmd{Tag: &u.themeButton})
						frameLayout(u, &r, &ops, size, 1.25)
					}
					if view == 22 {
						r.Source().Execute(key.FocusCmd{Tag: u.helpButtons["theme"]})
						frameLayout(u, &r, &ops, size, 1.25)
					}
					if view == 15 {
						u.confirmList.ScrollToEnd = true
						u.confirmList.Position.BeforeEnd = false
						frameLayout(u, &r, &ops, size, 1.25)
					}
					if err := w.Frame(&ops); err != nil {
						t.Fatal(err)
					}
					img := image.NewRGBA(image.Rectangle{Max: size})
					if err := w.Screenshot(img); err != nil {
						t.Fatal(err)
					}
					path := filepath.Join(dir, fmt.Sprintf("view-%02d-dark-%t-%dx%d.png", view, dark, size.X, size.Y))
					f, err := os.Create(path)
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(f, img)
					closeErr := f.Close()
					if err != nil {
						t.Fatal(err)
					}
					if closeErr != nil {
						t.Fatal(closeErr)
					}
				}
			}()
		}
	}
	t.Log("隔離假資料截圖：", dir)
}
