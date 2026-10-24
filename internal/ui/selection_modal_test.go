package ui

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/external"
)

func TestInstalledMemoryUnitsAndPreservedNumber(t *testing.T) {
	for _, unit := range []string{"KB", "MB"} {
		factor := int64(1024)
		if unit == "MB" {
			factor *= 1024
		}
		for _, text := range []string{"0", "1", " 002 ", strconv.FormatInt(math.MaxInt64/factor, 10)} {
			v, on, e := parseInstalledMinimum(text, unit)
			n, _ := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
			if e != nil || !on || v != n*factor {
				t.Fatal(unit, text, v, on, e)
			}
		}
		for _, text := range []string{"-1", "+1", "1.5", "1e3", "１", strconv.FormatInt(math.MaxInt64/factor+1, 10)} {
			if _, on, e := parseInstalledMinimum(text, unit); !on || e == nil {
				t.Fatal(unit, text)
			}
		}
		if _, on, e := parseInstalledMinimum(" ", unit); on || e != nil {
			t.Fatal(unit, on, e)
		}
	}
	u := layoutFixture()
	u.installedMinKB.SetText("100")
	var r input.Router
	var ops op.Ops
	u.page = appsPage
	u.installedUnit.kb.Click()
	frameLayout(u, &r, &ops, image.Pt(1200, 780), 1)
	if u.installedUnit.Text() != "KB" || u.installedMinKB.Text() != "100" {
		t.Fatal("切單位不應換算數字")
	}
	u.installedUnit.mb.Click()
	frameLayout(u, &r, &ops, image.Pt(1200, 780), 1)
	if u.installedUnit.Text() != "MB" || u.installedMinKB.Text() != "100" {
		t.Fatal("切單位不應換算數字")
	}
}

func TestAppPickerDraftSearchSortCancelAndIsolation(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	v := u.current()
	for i := 0; i < 160; i++ {
		v.Installed = append(v.Installed, device.Installed{Package: fmt.Sprintf("org.example.item%03d", i)})
	}
	u.snapshot.Devices = []application.View{v}
	u.traceSelected = cloneSelection([]string{"org.example.item159"})
	u.controlSelected = cloneSelection([]string{"org.example.game"})
	u.snapshot.Settings.ControlLists[scope(v)] = []string{"org.example.game"}
	u.openAppPicker(pickTrace, &u.pickerTrace)
	u.pickerSearch.SetText("item000")
	chosen, available := u.pickerGroups()
	if !slices.Equal(chosen, []string{"org.example.item159"}) || !slices.Equal(available, []string{"org.example.item000"}) {
		t.Fatal(chosen, available)
	}
	selection(u.picker.selected, "org.example.item000").Value = true
	chosen, available = u.pickerGroups()
	if len(chosen) != 2 || len(available) != 0 || chosen[0] != "org.example.item000" {
		t.Fatal(chosen, available)
	}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1200, 900), 1) }
	frame()
	frame()
	if !r.Source().Focused(&u.pickerSearch) {
		t.Fatal("搜尋應取得焦點")
	}
	u.appDisable.Click()
	frame()
	if len(s.commands) != 0 {
		t.Fatal("選取視窗不可執行背景停用", s.commands)
	}
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	if u.pickerOpen || !slices.Equal(selectedPackages(u.traceSelected), []string{"org.example.item159"}) {
		t.Fatal("Esc 不得套用")
	}
	u.openAppPicker(pickTrace, &u.pickerTrace)
	selection(u.picker.selected, "org.example.item000").Value = true
	u.picker.confirm.Click()
	frame()
	if !u.pickerOpen {
		t.Fatal("首擊不可套用選取")
	}
	u.picker.confirm.Click()
	frame()
	if u.pickerOpen || len(selectedPackages(u.traceSelected)) != 2 || len(selectedPackages(u.controlSelected)) != 1 || len(s.commands) != 0 {
		t.Fatal("確認只回填該功能")
	}
	u.openAppPicker(pickTrace, &u.pickerTrace)
	u.openDeviceTab("fixture-usb-3")
	if u.pickerOpen || len(selectedPackages(u.traceSelected)) != 0 {
		t.Fatal("草稿不可跨裝置")
	}
}

func TestAppPickerControlCandidatesAndSingleTarget(t *testing.T) {
	u := layoutFixture()
	v := u.current()
	v.SystemPackages = map[string]bool{"org.example.browser": true, "com.android.vending": true}
	v.Installed = append(v.Installed, device.Installed{Package: "com.android.vending"}, device.Installed{Package: "com.google.android.gms"}, device.Installed{Package: "android"})
	u.snapshot.Devices = []application.View{v}
	u.openAppPicker(pickControl, &u.pickerControl)
	for _, p := range u.picker.candidates {
		if device.AppControlCritical(p) {
			t.Fatal("不允許停用候選", p)
		}
	}
	if !slices.Contains(u.picker.candidates, "com.android.vending") {
		t.Fatal("商店未列入候選")
	}
	if !slices.Contains(u.picker.candidates, "org.example.browser") || !canAddControl(v, "org.example.browser") {
		t.Fatal("一般系統 App 必須能加入批次")
	}
	u.pickerSearch.SetText("Google Play")
	if _, got := u.pickerGroups(); len(got) != 1 || got[0] != "com.android.vending" {
		t.Fatal("無名稱帳本仍須能搜尋商店", got)
	}
	u.openAppPicker(pickAudit, &u.pickerAudit)
	u.picker.manual.SetText("org.uninstalled.history")
	u.picker.add.Click()
	var r input.Router
	var ops op.Ops
	frameLayout(u, &r, &ops, image.Pt(1200, 900), 1)
	u.picker.confirm.Click()
	frameLayout(u, &r, &ops, image.Pt(1200, 900), 1)
	u.picker.confirm.Click()
	frameLayout(u, &r, &ops, image.Pt(1200, 900), 1)
	if u.eventPackage.Text() != "org.uninstalled.history" {
		t.Fatal("必須保留未安裝套件輸入")
	}
}

func TestSystemAppClassificationAndManualControl(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, appsPage)
	v := u.current()
	for _, tc := range []struct{ pkg, want string }{{"org.example.browser", "系統"}, {"org.example.game", "一般"}, {"org.not.installed", "未知"}} {
		if got := appClassification(v, tc.pkg); got != tc.want {
			t.Fatal(tc.pkg, got)
		}
	}
	unknown := v
	unknown.SystemPackages = nil
	if appClassification(unknown, "org.example.browser") != "未知" || canAddControl(unknown, "org.example.browser") || appControlReason(unknown, "org.example.browser") == "" {
		t.Fatal("缺少分類不能冒稱一般或直接操作")
	}
	for _, pkg := range []string{"android", "com.google.android.gms", "com.android.systemui"} {
		if appControlReason(v, pkg) == "" || canAddControl(v, pkg) {
			t.Fatal("核心套件仍須限制", pkg)
		}
	}
	if appControlReason(v, "org.example.browser") != "" {
		t.Fatal("非核心系統 App 須開放手動啟停")
	}
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
	frame()
	frame()
	if !strings.Contains(semanticText(r.AppendSemantics(nil)), "一般") {
		t.Fatal("App 表格必須標示分類")
	}
	u.appActions["org.example.browser"].toggle.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "prepare-app-disable" || !slices.Equal(s.commands[0].Packages, []string{"org.example.browser"}) {
		t.Fatal("系統 App 單列須進既有確認流程", s.commands)
	}
	u.navigate(storePage)
	u.snapshot.Settings.ControlLists[scope(v)] = []string{"org.example.browser", "org.example.game", "org.not.installed"}
	frame()
	frame()
	text := semanticText(r.AppendSemantics(nil))
	for _, label := range []string{"系統", "一般", "未知"} {
		if !strings.Contains(text, label) {
			t.Fatal("批次列表缺少分類", label, text)
		}
	}
	u.openAppPicker(pickControl, &u.pickerControl)
	frame()
	frame()
	labels := choiceLabels(r.AppendSemantics(nil))
	for _, pkg := range []string{"org.example.browser", "org.example.game", "org.not.installed"} {
		label := statusParts(u.nameChoice(v, pkg).Text, pkg, appClassification(v, pkg))
		if _, ok := labels[label]; !ok {
			t.Fatal("選取視窗缺少個別 App 分類", label)
		}
	}
}

func TestAppPickerPointerSelectionAndOutsideIsolation(t *testing.T) {
	u := layoutFixture()
	u.page = storePage
	s := &recordingActions{accept: true}
	u.Service = s
	u.openAppPicker(pickControl, &u.pickerControl)
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1080), 1) }
	frame()
	frame()
	click := func(p image.Point) {
		r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(p.X), float32(p.Y))}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))})
		frame()
		frame()
	}
	pkg := "org.example.game"
	label := statusParts(u.nameChoice(u.current(), pkg).Text, pkg, appClassification(u.current(), pkg))
	bounds, ok := choiceLabels(r.AppendSemantics(nil))[label]
	if !ok {
		t.Fatal("找不到候選項目", label)
	}
	click(bounds.Min.Add(image.Pt(12, 12)))
	chosen, _ := u.pickerGroups()
	if !slices.Equal(chosen, []string{pkg}) || len(selectedPackages(u.controlSelected)) != 0 {
		t.Fatal("真指標勾選應立即移到已選草稿，不可先套用", chosen)
	}
	click(image.Pt(30, 400))
	if !u.pickerOpen || len(s.commands) != 0 {
		t.Fatal("外側不關閉選取，也不可穿透背景", s.commands)
	}
	u.picker.confirm.Click()
	frame()
	u.picker.confirm.Click()
	frame()
	if u.pickerOpen || len(s.commands) != 1 || s.commands[0].Kind != "control-list" || !slices.Equal(s.commands[0].Packages, []string{pkg}) || s.commands[0].Text != u.current().Connection {
		t.Fatal("確認只能保存清單，不可開始停用", s.commands)
	}
}

func TestSharedModalsKeepBackgroundGeometry(t *testing.T) {
	for _, kind := range []string{"confirmation", "help", "picker", "detail"} {
		t.Run(kind, func(t *testing.T) {
			u := layoutFixture()
			u.page = storePage
			var r input.Router
			var ops op.Ops
			frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1080), 1) }
			frame()
			frame()
			before := choiceLabels(r.AppendSemantics(nil))
			position, side, tabs := u.list.Position, u.sideList.Position, u.tabList.Position
			switch kind {
			case "confirmation":
				u.snapshot.Features.Confirmation = &application.FeatureConfirmation{Token: "fixed", Title: "測試確認", Expires: time.Now().Add(time.Minute)}
			case "help":
				u.helpTitle, u.helpText = "測試說明", "說明內容"
			case "picker":
				u.openAppPicker(pickControl, &u.pickerControl)
			case "detail":
				u.traceDetail = &external.Event{URI: "https://private.example/secret?token=sensitive"}
			}
			frame()
			frame()
			after := choiceLabels(r.AppendSemantics(nil))
			compared := 0
			for label, bounds := range before {
				if label == "選擇 App" {
					continue
				}
				if got, ok := after[label]; ok {
					if got != bounds {
						t.Fatalf("背景位移 %q: %v → %v", label, bounds, got)
					}
					compared++
				}
			}
			if compared < 5 || u.list.Position != position || u.sideList.Position != side || u.tabList.Position != tabs {
				t.Fatal("背景狀態改變", compared)
			}
		})
	}
}

func TestPickerFooterVisibleAtSmallSizes(t *testing.T) {
	for _, size := range []image.Point{image.Pt(680, 480), image.Pt(850, 600), image.Pt(1920, 1080)} {
		for _, scale := range []float32{1, 1.25, 2} {
			u := layoutFixture()
			u.openAppPicker(pickTrace, &u.pickerTrace)
			u.picker.advancedOpen = true
			var r input.Router
			var ops op.Ops
			frameLayout(u, &r, &ops, size, scale)
			frameLayout(u, &r, &ops, size, scale)
			labels := choiceLabels(r.AppendSemantics(nil))
			found := false
			for label, bounds := range labels {
				if strings.Contains(label, "雙擊確定") {
					found = true
					var measure op.Ops
					g := layout.Context{Ops: &measure, Constraints: layout.Constraints{Max: image.Pt(bounds.Dx(), 1000)}, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
					actual := image.Rectangle{Min: bounds.Min, Max: bounds.Min.Add(u.text("雙擊確定")(g).Size)}
					if !actual.In(image.Rectangle{Max: size}) {
						t.Fatal("確認超出視窗", size, scale, bounds)
					}
				}
			}
			if !found {
				t.Fatal("缺少確認", size, scale, semanticText(r.AppendSemantics(nil)))
			}
		}
	}
}

func TestExternalHistorySelectionDoesNotChangeLiveAndDetailsMaskURI(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, externalPage)
	v := u.current()
	e := external.Event{At: time.Now(), Received: time.Now(), SourcePackage: "org.example.game", TargetPackage: "org.example.browser", URI: "https://private.example/secret?token=sensitive"}
	u.snapshot.Features.Traces = map[string]application.TraceView{v.Serial: {Status: "running", All: false, Packages: []string{"org.example.game"}, Events: []external.Event{e}}}
	u.traceSelected = cloneSelection([]string{"org.example.game"})
	u.traceHistorySelected = cloneSelection([]string{"org.example.browser"})
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1080), 1) }
	frame()
	frame()
	if strings.Contains(semanticText(r.AppendSemantics(nil)), "sensitive") {
		t.Fatal("清單不可揭露 URI")
	}
	u.traceDetails[traceEventKey(e)].Click()
	frame()
	frame()
	if u.traceDetail == nil || strings.Contains(semanticText(r.AppendSemantics(nil)), "sensitive") {
		t.Fatal("開詳情不可自動揭露")
	}
	if !r.Source().Focused(&u.traceDetailClose) {
		t.Fatal("詳情應聚焦關閉")
	}
	u.traceReveal.Value = true
	frame()
	if !strings.Contains(semanticText(r.AppendSemantics(nil)), "sensitive") {
		t.Fatal("當筆明確揭露未生效")
	}
	u.closeTraceDetail(layout.Context{Ops: &ops})
	frame()
	frame()
	if !r.Source().Focused(u.traceDetails[traceEventKey(e)]) {
		t.Fatal("關閉詳情應回到觸發按鈕")
	}
	u.traceTabs[1].Click()
	frame()
	u.traceHistoryAll.Value = false
	u.traceHistory.Click()
	frame()
	if len(s.commands) != 2 || s.commands[0].Kind != "trace-history" || !s.commands[0].All || s.commands[1].Kind != "trace-history" || s.commands[1].All || !slices.Equal(s.commands[1].Packages, []string{"org.example.browser"}) || u.snapshot.Features.Traces[v.Serial].Status != "running" || !selection(u.traceSelected, "org.example.game").Value {
		t.Fatal(s.commands)
	}
}

func TestLiveTraceFirstRecordVisibleInSmallWindow(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, externalPage)
	e := external.Event{At: time.Now(), SourcePackage: "org.example.game", TargetPackage: "org.example.browser", URI: "https://example.invalid/private"}
	u.snapshot.Features.Traces = map[string]application.TraceView{u.current().Serial: {Status: "running", All: true, Events: []external.Event{e}}}
	var r input.Router
	var ops op.Ops
	size := image.Pt(850, 600)
	frameLayout(u, &r, &ops, size, 1.25)
	frameLayout(u, &r, &ops, size, 1.25)
	for label, bounds := range choiceLabels(r.AppendSemantics(nil)) {
		if label == "org.example.game" {
			var measure op.Ops
			g := layout.Context{Ops: &measure, Constraints: layout.Constraints{Max: image.Pt(bounds.Dx(), 1000)}, Metric: unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25}}
			actual := image.Rectangle{Min: bounds.Min, Max: bounds.Min.Add(u.note(label)(g).Size)}
			if !actual.In(image.Rectangle{Max: size}) {
				t.Fatal("首筆紀錄不應被停用中的來源欄位擠出視窗", actual)
			}
			return
		}
	}
	t.Fatal("缺少首筆紀錄")
}

func TestLiveTraceReadingAnchorSurvivesDialogAndNewRecords(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, externalPage)
	var events []external.Event
	for i := 0; i < 30; i++ {
		events = append(events, external.Event{At: time.Unix(int64(1000-i), 0), SourcePackage: "org.example.game", TargetPackage: "org.example.browser"})
	}
	serial := u.current().Serial
	u.snapshot.Features.Traces = map[string]application.TraceView{serial: {Status: "running", All: true, Events: events}}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1200, 780), 1) }
	frame()
	u.traceTable.Vertical.First, u.traceTable.Vertical.Offset = 8, 3
	frame()
	before := u.traceTable.Vertical
	u.traceDetail = &events[8]
	updated := u.snapshot.Features.Traces[serial]
	updated.Events = append([]external.Event{{At: time.Unix(1003, 0)}, {At: time.Unix(1002, 0)}, {At: time.Unix(1001, 0)}}, events...)
	u.snapshot.Features.Traces[serial] = updated
	frame()
	frame()
	if u.traceTable.Vertical != before {
		t.Fatal("詳情開啟時不可提交背景捲動", before, u.traceTable.Vertical)
	}
	u.traceDetail = nil
	frame()
	if u.traceTable.Vertical.First != before.First+3 || u.traceTable.Vertical.Offset != before.Offset {
		t.Fatal("關閉後須維持原紀錄的閱讀位置，不可漏掉新增筆數的位移補償", before, u.traceTable.Vertical)
	}
}
