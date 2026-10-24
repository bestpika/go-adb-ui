package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/store"
)

// Gio labels inherit their text viewport, which can be unbounded in a list.
// Use the containing control's actual hit bounds, and traverse only tree roots.
func boundedSemanticLabels(nodes []input.SemanticNode, viewport image.Rectangle) map[string]image.Rectangle {
	labels := map[string]image.Rectangle{}
	var visit func(input.SemanticNode, image.Rectangle, image.Rectangle)
	visit = func(n input.SemanticNode, clip, button image.Rectangle) {
		clip = clip.Intersect(n.Desc.Bounds)
		if n.Desc.Class == semantic.Button || n.Desc.Class == semantic.CheckBox {
			button = n.Desc.Bounds
		}
		if n.Desc.Label != "" && !clip.Empty() {
			b := clip
			if !button.Empty() {
				b = button
			}
			labels[n.Desc.Label] = b
		}
		for _, child := range n.Children {
			visit(child, clip, button)
		}
	}
	for _, n := range nodes {
		if n.ParentID == 0 {
			visit(n, viewport, image.Rectangle{})
		}
	}
	return labels
}

func workspaceLabels(r *input.Router) map[string]image.Rectangle {
	return boundedSemanticLabels(r.AppendSemantics(nil), image.Rect(0, 0, 1920, 1000))
}

func clickSemantic(t *testing.T, r *input.Router, label string, frame func()) {
	t.Helper()
	b := workspaceLabels(r)[label]
	if b.Empty() {
		t.Fatalf("找不到可操作項目：%q", label)
	}
	p := b.Min.Add(b.Size().Div(2))
	r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(float32(p.X), float32(p.Y))}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(float32(p.X), float32(p.Y))})
	frame()
	frame()
}

func pressPopupKey(r *input.Router, name key.Name, frame func()) {
	r.Queue(key.Event{Name: name, State: key.Press}, key.Event{Name: name, State: key.Release})
	frame()
	frame()
}

func TestGioviewWorkspaceShowsSixCompleteApps(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, appsPage)
	v := &u.snapshot.Devices[0]
	for i := range 40 {
		pkg := fmt.Sprintf("org.example.density%02d", i)
		v.Installed = append(v.Installed, device.Installed{Package: pkg})
		v.Names[pkg] = appname.Name{Package: pkg, Imported: fmt.Sprintf("桌面項目 %02d", i)}
		v.AppRanking = append(v.AppRanking, device.RankedApp{Package: pkg, Status: "valid", PSS: int64(200-i) << 20})
	}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
	frame()
	frame()
	labels := workspaceLabels(&r)
	footerTop := 1000
	for label, b := range labels {
		if strings.HasPrefix(label, "可用 RAM ") {
			footerTop = min(footerTop, b.Min.Y)
		}
	}
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1.25}}
	complete := 0
	for label, b := range labels {
		if strings.HasPrefix(label, "org.example.") && !b.Empty() && b.Max.Y+gtx.Dp(12) <= footerTop {
			complete++
		}
	}
	if complete < 6 {
		t.Fatalf("標準桌面必須至少六筆完整 App，現有 %d，資料區底 %d，工具列 %+v", complete, footerTop, u.toolbarList.Position)
	}
	if p := u.toolbarList.Position; p.First != 0 || p.Offset != 0 || p.Count != len(u.ordinaryRows()) {
		t.Fatalf("正常桌面工具列不可另行捲動：%+v", p)
	}
	if b := labels["所有裝置及連線"]; b.Empty() || b.Min.X < gtx.Dp(212) {
		t.Fatal("裝置分頁應位於左導覽右側的工作區頂端", b)
	}
}

func TestUnitPopupAnchorsWithoutMovingTableAndDiscardsBackground(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, appsPage)
	s := &recordingActions{accept: true}
	u.Service = s
	u.installedMinKB.SetText("100")
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
	frame()
	frame()
	before := workspaceLabels(&r)
	trigger := before["MB ▾"]
	clickSemantic(t, &r, "MB ▾", frame)
	if !u.installedUnit.open || u.popup.bounds.Dx() > 175 {
		t.Fatal("單位應為緊湊選單", u.installedUnit.open, u.popup.bounds, "觸發", trigger)
	}
	labels := workspaceLabels(&r)
	if got := labels["App 名稱"]; got != before["App 名稱"] {
		t.Fatal("浮動選單不得推動表格", before["App 名稱"], got)
	}
	if b := labels["KB"]; b.Empty() || b.Min.X < trigger.Min.X-10 || b.Min.X > trigger.Max.X+10 || b.Min.Y < trigger.Min.Y {
		t.Fatal("滑鼠開啟的單位選單必須貼近觸發欄位", trigger, b, u.popup.anchor, u.popup.bounds)
	}
	u.scan.Click()
	u.rowActions(u.current(), "org.example.player").stop.Click()
	frame()
	clickSemantic(t, &r, "KB", frame)
	if u.installedUnit.open || u.installedUnit.Text() != "KB" || u.installedMinKB.Text() != "100" || len(s.commands) != 0 {
		t.Fatal("只更換單位，保數字且丟棄背景操作", s.commands)
	}
	if !r.Source().Focused(&u.installedUnit.toggle) {
		t.Fatal("選取後應返回單位觸發按鈕")
	}
	clickSemantic(t, &r, "KB ▾", frame)
	clickSemantic(t, &r, "音樂播放器", frame)
	if u.installedUnit.open || len(s.commands) != 0 {
		t.Fatal("外點只關選單，不穿透背景", s.commands)
	}
}

func TestAppPopupKeyboardDetailsAndIdentity(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, appsPage)
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
	frame()
	frame()
	a := u.rowActions(u.current(), "org.example.player")
	anchor := u.popupAnchors[&a.more]
	r.Source().Execute(key.FocusCmd{Tag: &a.more})
	frame()
	pressPopupKey(&r, key.NameReturn, frame)
	if !u.appDialog.open || !u.appDialog.menu || anchor.Empty() || u.popup.anchor != anchor || u.popup.bounds.Dx() > 388 {
		t.Fatal("鍵盤開啟亦須定位於原 App 的更多按鈕旁", anchor, u.popup.anchor, u.popup.bounds)
	}
	pressPopupKey(&r, key.NameEnd, frame)
	if !r.Source().Focused(&u.appDialog.play) {
		t.Fatal("End 應移到選單最後可操作項目")
	}
	pressPopupKey(&r, key.NameHome, frame)
	pressPopupKey(&r, key.NameReturn, frame)
	if !u.appDialog.open || u.appDialog.menu {
		t.Fatal("程序詳情應另開適量視窗，而非將整個選單塞入視窗")
	}
	if text := semanticText(r.AppendSemantics(nil)); strings.Contains(text, "無法核對套件歸屬") || strings.Contains(text, "共用 UID 與未知") {
		t.Fatal("個別 App 詳情不可混入其他未歸屬用量", text)
	}
	pressPopupKey(&r, key.NameEscape, frame)
	if u.appDialog.open || !r.Source().Focused(&a.more) {
		t.Fatal("關閉詳情應回到原 App 的更多按鈕")
	}
	a.more.Click()
	frame()
	u.snapshot.Devices[0].Connection = "another-connection"
	frame()
	if u.appDialog.open || len(s.commands) != 0 {
		t.Fatal("原連線失效必須關選單且不派送操作", s.commands)
	}
}

func TestScopePopupKeyboardScrollAndReadOnlyTarget(t *testing.T) {
	u := layoutFixture()
	u.showHome()
	u.page = externalPage
	s := &recordingActions{accept: true}
	u.Service = s
	for i := range 40 {
		u.snapshot.Features.Scopes = append(u.snapshot.Features.Scopes, store.LaunchScope{Device: fmt.Sprintf("%032x", i+100), User: i})
	}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
	frame()
	frame()
	before := workspaceLabels(&r)["手機時間"]
	clickSemantic(t, &r, "範圍：所有裝置與使用者 ▾", frame)
	if !u.traceScopeOpen || !r.Source().Focused(&u.traceScopeSearch) || workspaceLabels(&r)["手機時間"] != before {
		t.Fatal("裝置搜尋選單應取得焦點且不推動表格", u.traceScopeOpen, r.Source().Focused(&u.traceScopeSearch), before, workspaceLabels(&r)["手機時間"])
	}
	pressPopupKey(&r, key.NameDownArrow, frame)
	pressPopupKey(&r, key.NameEnd, frame)
	last := u.snapshot.Features.Scopes[39]
	k := application.TraceHistoryKey(last.Device, last.User)
	if !r.Source().Focused(u.traceScopeButtons[k]) || u.traceScopeMenu.OptionList.Position.First == 0 {
		t.Fatal("鍵盤必須能捲動並聚焦最後保存範圍", u.traceScopeMenu.OptionList.Position)
	}
	r.Source().Execute(key.FocusCmd{Tag: &u.traceScopeSearch})
	u.traceScopeSearch.SetText(last.Device)
	frame()
	pressPopupKey(&r, key.NameDownArrow, frame)
	if !r.Source().Focused(&u.traceCurrent) || u.traceScopeMenu.OptionList.Position.First != 0 {
		t.Fatal("範圍搜尋後向下必須回到可見的第一項", u.traceScopeMenu.OptionList.Position)
	}
	pressPopupKey(&r, key.NameEnd, frame)
	pressPopupKey(&r, key.NameReturn, frame)
	if u.traceScopeOpen || len(s.commands) != 1 || s.commands[0].Kind != "trace-history" || s.commands[0].Serial != "" || s.commands[0].Device != last.Device || s.commands[0].User != last.User {
		t.Fatal("只查詢選定的本機範圍，不操作手機", s.commands)
	}
}

func TestPopupBoundsAndPurposeSizedDialogs(t *testing.T) {
	for _, size := range []image.Point{image.Pt(680, 420), image.Pt(1536, 752)} {
		for _, anchor := range []image.Rectangle{image.Rect(0, 0, 40, 40), image.Rect(size.X-40, size.Y-40, size.X, size.Y)} {
			panel := image.Pt(310, 300)
			p := popupPosition(size, panel, anchor, 8)
			if bounds := (image.Rectangle{Min: p, Max: p.Add(panel)}); !bounds.In(image.Rectangle{Min: image.Pt(8, 8), Max: size.Sub(image.Pt(8, 8))}) {
				t.Fatal("浮動選單應翻轉或靠邊配置，不能超出工作區", size, anchor, bounds)
			}
		}
	}
	u := layoutFixture()
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1.25}}
	u.helpText = "簡短說明"
	help := u.dialogSize(gtx)
	u.helpText = ""
	u.pickerOpen = true
	picker := u.dialogSize(gtx)
	if help.X >= picker.X || help.Y >= picker.Y {
		t.Fatal("一般說明不應使用 App 選取的大型面板", help, picker)
	}
	u.pickerOpen = false
	u.helpTitle = "說明"
	var r input.Router
	var ops op.Ops
	measure := func(text string) int {
		u.helpText = text
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25}, Constraints: layout.Exact(image.Pt(1920, 940))}
		height := 0
		u.modalOverlay(gtx, &u.helpOutside, &u.helpSurface, func(gtx layout.Context) layout.Dimensions {
			d := u.helpPanel(gtx)
			height = d.Size.Y
			return d
		})
		r.Frame(&ops)
		return height
	}
	short := measure("簡短說明")
	long := measure(strings.Repeat("這是較長的說明文字，內容需捲動但關閉仍固定。", 100))
	if short >= long || long > help.Y {
		t.Fatal("說明面板須依內容縮高，長文維持用途上限與可捲動內文", short, long, help)
	}
	for _, compact := range []bool{true, false} {
		u.helpText = ""
		if compact {
			u.helpText = "簡短說明"
		}
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1.25}, Constraints: layout.Constraints{Min: image.Pt(280, 120), Max: image.Pt(900, 550)}}
		want := image.Pt(900, 550)
		if compact {
			want.Y = 120
		}
		if got := u.dialogBackground(gtx).Size; got != want {
			t.Fatal("短內容也須填滿彈窗寬度；只有適量彈窗依內容縮高", compact, got, want)
		}
	}
}

func TestInlinePopupCannotReviveAfterLeavingDevice(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, appsPage)
	device := u.deviceUI
	device.installedUnit.open, device.traceScopeOpen = true, true
	u.showHome()
	if device.installedUnit.open || device.traceScopeOpen {
		t.Fatal("切回首頁必須撤銷原裝置的暫時選單")
	}
	u.openDeviceTab(u.snapshot.Devices[0].Serial)
	if u.installedUnit.open || u.traceScopeOpen {
		t.Fatal("重新切回裝置不可復活舊選單")
	}
}
