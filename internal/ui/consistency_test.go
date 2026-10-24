package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func TestConfirmationUsesExactly500Milliseconds(t *testing.T) {
	if confirmInterval != 500*time.Millisecond {
		t.Fatal(confirmInterval)
	}
	for _, delay := range []time.Duration{499 * time.Millisecond, 500 * time.Millisecond, 501 * time.Millisecond} {
		var g doubleConfirm
		now := time.Unix(100, 0)
		if g.accept(now, "target") || g.accept(now.Add(delay), "target") != (delay <= 500*time.Millisecond) {
			t.Fatal(delay)
		}
	}
}

func TestSubfunctionMatrixPreservesPageAndBlocksBackground(t *testing.T) {
	for _, kind := range []string{"sampling", "tracking", "root", "preparation", "event", "marker"} {
		t.Run(kind, func(t *testing.T) {
			u := layoutFixture()
			fake := &recordingActions{accept: true}
			u.Service = fake
			page := 2
			if kind == "sampling" {
				page = 0
			}
			if kind == "preparation" {
				page = 4
			}
			if kind == "event" {
				page = 3
				u.ruleTab = 1
			}
			fixtureRoute(u, page)
			u.packageEditor.SetText("org.example.player")
			u.gamePackage.SetText("org.example.game")
			u.snapshot.EventPage = &store.EventPage{Events: []store.Event{{ID: 1, Device: "record-device", User: 10, Session: "record-session", Package: "org.example.player", Detail: "完整稽核原因"}}}
			if u.snapshot.HistoryPlot == nil {
				u.snapshot.HistoryPlot = &store.Comparison{}
			}
			u.snapshot.HistoryPlot.Markers = []store.ChartMarker{{ID: "marker", At: time.Now(), Package: "org.example.player", Detail: "完整事件原因"}}
			var r input.Router
			var ops op.Ops
			frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
			frame()
			frame()
			originalTab, originalPage := u.activeTab, u.page
			safetyBounds := workspaceLabels(&r)["緊急停用"]
			switch kind {
			case "sampling":
				u.deviceDetailButtons[u.current().Serial].Click()
			case "tracking":
				u.advanced[0].Click()
			case "root":
				u.advanced[1].Click()
			case "preparation":
				u.advanced[2].Click()
			case "event":
				u.eventRows()
				u.eventButtons[1].Click()
			case "marker":
				u.markerRows(u.snapshot.HistoryPlot)
				u.historyMarkerButtons["marker"].Click()
			}
			frame()
			frame()
			if u.subfunction == nil || !u.modalOpen() {
				t.Fatal("子功能未使用共用視窗")
			}
			if current := workspaceLabels(&r)["緊急停用"]; safetyBounds.Empty() || current != safetyBounds {
				t.Fatal("子功能改變全域安全控制的位置", safetyBounds, current)
			}
			if u.page != originalPage || u.activeTab != originalTab {
				t.Fatal("開窗改變原頁")
			}
			if kind == "event" && !strings.Contains(strings.Join(u.subfunction.details, ""), "record-device") {
				t.Fatal("稽核所屬身分遺失")
			}
			u.scan.Click()
			u.saveADB.Click()
			u.nav[6].Click()
			frame()
			if len(fake.commands) != 0 || u.page != originalPage {
				t.Fatal("子功能背景操作穿透", fake.commands)
			}
			u.subfunction.close.Click()
			frame()
			frame()
			if u.subfunction != nil || u.page != originalPage || u.activeTab != originalTab {
				t.Fatal("關閉未回原頁")
			}
		})
	}
}

func TestSubfunctionPinsPackageAndRevokesChangedConnection(t *testing.T) {
	for _, action := range []string{"stop", "changed-connection", "changed-identity"} {
		t.Run(action, func(t *testing.T) {
			u := layoutFixture()
			fixtureRoute(u, 2)
			fake := &recordingActions{accept: true}
			u.Service = fake
			u.packageEditor.SetText("org.example.player")
			var r input.Router
			var ops op.Ops
			frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
			frame()
			frame()
			u.advanced[0].Click()
			frame()
			frame()
			u.packageEditor.SetText("org.example.changed")
			if action == "changed-connection" {
				u.snapshot.Devices[0].Connection = "new"
			}
			if action == "changed-identity" {
				u.snapshot.Devices[0].Identity.User++
			}
			u.prepareStop.Click()
			frame()
			if action == "stop" {
				if len(fake.commands) != 1 || fake.commands[0].Kind != "prepare-stop" || fake.commands[0].Package != "org.example.player" {
					t.Fatal(fake.commands)
				}
			} else if len(fake.commands) != 0 || u.subfunction != nil {
				t.Fatal("連線改變仍接受舊操作", fake.commands)
			}
		})
	}
}

func TestSubfunctionImportReturnsToVisibleOriginalTrigger(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, 2)
	u.Service = &recordingActions{accept: true}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
	u.list.ScrollTo(len(u.ordinaryRows()) - 1)
	frame()
	frame()
	position := u.list.Position
	clickSemantic(t, &r, "名稱、別名與手動停止", frame)
	u.importOpen.Click()
	frame()
	frame()
	if !u.importExpanded || u.subfunction != nil || u.importReturn != &u.advanced[0] || u.page != 2 {
		t.Fatal("切入匯入未保留原頁與可見觸發")
	}
	u.importClose.Click()
	frame()
	frame()
	if u.importExpanded || !r.Source().Focused(&u.advanced[0]) || u.list.Position.First != position.First || u.list.Position.Offset != position.Offset {
		t.Fatal("關閉匯入未回原觸發焦點")
	}
}

func TestActionBarOverflowKeyboardAndDisabledState(t *testing.T) {
	u := layoutFixture()
	u.showHome()
	u.navigate(6)
	u.localMessage = ""
	fake := &recordingActions{accept: true}
	u.Service = fake
	var r input.Router
	var ops op.Ops
	size := image.Pt(680, 600)
	frame := func() { frameLayout(u, &r, &ops, size, 1.5) }
	frame()
	frame()
	s := u.actionBars["/adb"]
	if s == nil || len(s.hidden) == 0 {
		t.Fatal("次要操作未收納")
	}
	for _, a := range s.hidden {
		if a.button == &u.saveADB {
			t.Fatal("主要操作被隱藏")
		}
	}
	s.toggle.Click()
	frame()
	frame()
	if u.actionMenu == nil || u.popup.anchor.Empty() || u.popup.bounds.Dx() > 480 {
		t.Fatal("貼附選單定位或尺寸", u.popup)
	}
	u.scan.Click()
	frame()
	if len(fake.commands) != 0 {
		t.Fatal("選單背景穿透", fake.commands)
	}
	if u.snapshot.ToolChecks == nil {
		u.snapshot.ToolChecks = map[string]application.ToolCheck{}
	}
	check := u.snapshot.ToolChecks["adb"]
	check.Status = "running"
	u.snapshot.ToolChecks["adb"] = check
	u.checkADB.Click()
	frame()
	if len(fake.commands) != 0 || u.actionMenu == nil {
		t.Fatal("停用中的操作被派發")
	}
	check.Status = "ready"
	u.snapshot.ToolChecks["adb"] = check
	frame()
	pressPopupKey(&r, key.NameEnd, frame)
	if !r.Source().Focused(&u.checkADB) {
		t.Fatal("長選單鍵盤焦點未到可用項目")
	}
	pressPopupKey(&r, key.NameReturn, frame)
	if len(fake.commands) != 1 || fake.commands[0].Kind != "check-tool" || u.actionMenu != nil {
		t.Fatal(fake.commands)
	}
	size = image.Pt(1920, 1000)
	frame()
	frame()
	if len(s.hidden) != 0 {
		t.Fatal("放大後未恢復可見次要操作")
	}
}

func TestFormRowHasSharedDesktopAndNarrowLayout(t *testing.T) {
	u := layoutFixture()
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, width := range []int{360, 640} {
			var ops op.Ops
			controlWidth := 0
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Constraints: layout.Constraints{Max: image.Pt(int(float32(width)*scale), 1000)}}
			u.formRow("統一標籤", func(gtx layout.Context) layout.Dimensions {
				controlWidth = gtx.Constraints.Max.X
				return layout.Dimensions{Size: image.Pt(controlWidth, gtx.Dp(40))}
			})(gtx)
			want := gtx.Constraints.Max.X
			if width >= 420 {
				want -= want / 4
			}
			if controlWidth != want {
				t.Fatal(scale, width, controlWidth, want)
			}
		}
	}
}

func TestSettingsPopupPreservesBackgroundFormGeometry(t *testing.T) {
	u := layoutFixture()
	u.showHome()
	u.navigate(6)
	u.localMessage = ""
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(700, 800), 1.5) }
	u.list.ScrollTo(len(u.ordinaryRows()) - 1)
	frame()
	frame()
	s := u.actionBars["/adb"]
	if s == nil || len(s.hidden) == 0 {
		t.Fatal("缺少可驗證的工具列貼附選單")
	}
	before, position := u.popupAnchors[&s.toggle], u.list.Position
	if before.Empty() {
		t.Fatal("觸發點未實際配置")
	}
	s.toggle.Click()
	frame()
	frame()
	if u.actionMenu == nil || u.popupAnchors[&s.toggle] != before || u.list.Position.First != position.First || u.list.Position.Offset != position.Offset {
		t.Fatal("開窗改變背景表單或工具列位置", before, u.popupAnchors[&s.toggle])
	}
	for _, page := range []int{5, 6, 7, githubPage} {
		u.page = page
		u.actionMenu = nil
		u.helpText = ""
		measure := func() layout.Dimensions {
			ops.Reset()
			gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25}, Constraints: layout.Constraints{Max: image.Pt(800, 600)}}
			return u.editor(&u.adb, "共用設定標籤", "路徑")(gtx)
		}
		normal := measure()
		u.helpText, u.renderingBackground = "說明", true
		background := measure()
		u.renderingBackground = false
		foreground := measure()
		if background.Size != normal.Size || foreground.Size.Y <= normal.Size.Y {
			t.Fatal("背景與前景表單用途混用", page, normal, background, foreground)
		}
	}
}
