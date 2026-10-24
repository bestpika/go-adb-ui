package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/x/component"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/external"
)

func TestDesktopInstalledSortingAndFixedPackageActions(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, appsPage)
	s := &recordingActions{accept: true}
	u.Service = s
	v := &u.snapshot.Devices[0]
	v.Installed = append(v.Installed, device.Installed{Package: "org.example.missing"})
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
	frame()
	frame()
	labels := choiceLabels(r.AppendSemantics(nil))
	for _, label := range []string{"600.0 MiB", "停止", "停用", "記憶體 PSS ↓", "示範遊戲 · Adventure"} {
		bounds, ok := labels[label]
		if !ok || bounds.Empty() || !bounds.In(image.Rect(0, 0, 1920, 1000)) {
			t.Fatalf("桌面主頁必須直接顯示 %q：%v", label, bounds)
		}
	}
	u.appSortMemory.Click()
	frame()
	entries := u.installedEntries(*v)
	if entries[0].pkg != "org.example.player" || entries[len(entries)-1].pkg != "org.example.missing" {
		t.Fatal("升冪仍須將缺值排最後", entries)
	}
	a := u.appActions["org.example.player"]
	a.stop.Click()
	// A ranking update cannot redirect an already selected action to another row.
	slices.Reverse(v.AppRanking)
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "prepare-stop" || s.commands[0].Package != "org.example.player" || s.commands[0].Serial != v.Serial {
		t.Fatal(s.commands)
	}
}

func TestGlobalHistoryHasNoDeviceTrackingControls(t *testing.T) {
	u := layoutFixture()
	u.showHome()
	u.page = externalPage
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	for range 2 {
		frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25)
	}
	text := semanticText(r.AppendSemantics(nil))
	for _, unwanted := range []string{"開始追蹤", "停止追蹤", "目前追蹤"} {
		if strings.Contains(text, unwanted) {
			t.Fatal("全域頁不可呈現裝置追蹤控制", text)
		}
	}
	u.queryTraceHistory(false)
	if len(s.commands) != 1 || s.commands[0].Kind != "trace-history" || s.commands[0].Serial != "" || s.commands[0].Device != "" {
		t.Fatal("全域預設必須查所有裝置歷史", s.commands)
	}
	u.snapshot.Features.Traces = map[string]application.TraceView{application.TraceHistoryKey("", 0): {Status: "history-all"}}
	if view := u.externalView(application.View{Identity: u.snapshot.Devices[0].Identity}); view.Status != "history-all" {
		t.Fatal("全域不得沿用殘留的裝置範圍", view)
	}
}

func TestDesktopColumnWidthsUseViewportAndKeepRemainders(t *testing.T) {
	columns := []desktopColumn{{minWidth: 170}, {minWidth: 170}, {minWidth: 210, weight: 1}, {minWidth: 210, weight: 1}, {minWidth: 230, weight: 2}, {minWidth: 90}}
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		gtx := layout.Context{Metric: unit.Metric{PxPerDp: scale}}
		base := 0
		for _, column := range columns {
			base += gtx.Dp(column.minWidth)
		}
		for extra := -3; extra <= 101; extra++ {
			viewport, total := base+extra, 0
			for i, column := range columns {
				width := desktopColumnWidth(gtx, viewport, columns, i)
				if width < gtx.Dp(column.minWidth) || column.weight == 0 && width != gtx.Dp(column.minWidth) {
					t.Fatalf("固定欄或最小寬度改變：比例 %v，欄 %d，寬 %d", scale, i, width)
				}
				total += width
			}
			if total != max(base, viewport) {
				t.Fatalf("整數餘數造成欄寬溢出：比例 %v，總寬 %d，視埠 %d", scale, total, viewport)
			}
		}
	}
}

func TestDesktopTablesFitViewportAndRecoverAfterNarrowScroll(t *testing.T) {
	for _, table := range []struct {
		name, lastLabel string
		page, columns   int
		inset           unit.Dp
		state           func(*Window) *component.GridState
	}{
		{"apps", "停止", appsPage, 4, 32, func(u *Window) *component.GridState { return &u.installedTable }},
		{"batch", "最近執行結果／限制", storePage, 3, 32, func(u *Window) *component.GridState { return &u.controlTable }},
		{"history", "詳情", externalPage, 6, 32, func(u *Window) *component.GridState { return &u.traceTable }},
		{"catalog", "編輯", catalogPage, 4, 36, func(u *Window) *component.GridState { return &u.catalogTable }},
	} {
		for _, screen := range []struct {
			width int
			scale float32
		}{{1920, 1}, {1920, 1.25}, {1921, 1.25}, {2560, 1.5}} {
			t.Run(fmt.Sprintf("%s/%d/%v", table.name, screen.width, screen.scale), func(t *testing.T) {
				u := layoutFixture()
				fixtureRoute(u, table.page)
				v := u.current()
				u.snapshot.Settings.ControlLists[scope(v)] = []string{"org.example.game", "org.example.player"}
				u.snapshot.Features.Catalog = catalog.Document{Format: 2, Aliases: map[string]string{"org.example.game": "我的遊戲"}}
				if table.page == externalPage {
					u.showHome()
					u.page = externalPage
					e := external.Event{At: time.Now(), RecordDevice: v.Identity.ID, SourcePackage: "org.example.game", TargetPackage: "org.example.browser", URI: "https://example.invalid/private?token=fixture"}
					u.snapshot.Features.Traces = map[string]application.TraceView{application.TraceHistoryKey("", 0): {Status: "history", All: true, Events: []external.Event{e}}}
				}
				state := table.state(u)
				var r input.Router
				var ops op.Ops
				size := image.Pt(screen.width, 1000)
				frame := func() {
					for range 2 {
						frameLayout(u, &r, &ops, size, screen.scale)
					}
				}
				checkLastVisible := func() {
					t.Helper()
					var visible bool
					var visit func([]input.SemanticNode)
					visit = func(nodes []input.SemanticNode) {
						for _, node := range nodes {
							if node.Desc.Label == table.lastLabel && !node.Desc.Bounds.Empty() && node.Desc.Bounds.In(image.Rectangle{Max: size}) {
								visible = true
							}
							visit(node.Children)
						}
					}
					visit(r.AppendSemantics(nil))
					if !visible {
						t.Fatalf("右側欄位／操作未完整可見：%s", table.lastLabel)
					}
				}
				checkFits := func() {
					t.Helper()
					gtx := layout.Context{Metric: unit.Metric{PxPerDp: screen.scale}}
					viewport := size.X - gtx.Dp(212) - gtx.Dp(table.inset) - gtx.Dp(component.Table(u.theme, state).VScrollbarStyle.Width())
					// Gio 估算總寬時使用 float32，容許向下取整一個像素，但不能溢出。
					if state.Horizontal.Length > viewport || state.Horizontal.Length < viewport-1 || state.Horizontal.First != 0 || state.Horizontal.Offset != 0 || state.Horizontal.Last != table.columns-1 {
						t.Fatalf("正常桌面不應有橫向溢出：視埠 %d，狀態 %+v", viewport, state.Horizontal)
					}
					checkLastVisible()
				}
				frame()
				checkFits()
				if table.page == externalPage {
					labels := choiceLabels(r.AppendSemantics(nil))
					gtx := layout.Context{Metric: unit.Metric{PxPerDp: screen.scale}}
					if width := labels["裝置／使用者"].Min.X - labels["手機時間"].Min.X; width != gtx.Dp(170) {
						t.Fatalf("時間欄不應吸收剩餘空間：%d", width)
					}
				}
				size.X = 850
				frame()
				gtx := layout.Context{Metric: unit.Metric{PxPerDp: screen.scale}}
				viewport := size.X - gtx.Dp(table.inset) - gtx.Dp(component.Table(u.theme, state).VScrollbarStyle.Width())
				if state.Horizontal.Length <= viewport {
					t.Fatal("窄窗應保留最小欄寬並可橫向捲動")
				}
				state.Horizontal.First, state.Horizontal.Offset = table.columns-1, 0
				frame()
				checkLastVisible()
				size.X = screen.width
				frame()
				checkFits()
			})
		}
	}
}
