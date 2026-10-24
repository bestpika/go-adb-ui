package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/bestpika/go-adb-ui/internal/config"
)

func TestIconTooltipInput(t *testing.T) {
	u := layoutFixture()
	var r input.Router
	var ops op.Ops
	now := time.Now()
	clicked, enabled, visible := 0, true, true
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: r.Source(), Constraints: layout.Exact(image.Pt(240, 120)), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now}
		if u.scan.Clicked(gtx) {
			clicked++
		}
		u.applyTheme()
		u.beginTooltips(gtx)
		if visible {
			ctx := gtx
			if !enabled {
				ctx = ctx.Disabled()
			}
			d := u.iconButton(&u.scan, iconRefresh, "重新偵測裝置")(ctx)
			if d.Size != image.Pt(40, 40) {
				t.Fatal("圖示目標應維持 40 dp，不拉長", d)
			}
		}
		u.layoutTooltip(gtx)
		r.Frame(&ops)
	}
	frame()
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(20, 20)})
	frame()
	if u.tips.text != "" {
		t.Fatal("滑入後應短暫等待再提示")
	}
	now = now.Add(600 * time.Millisecond)
	frame()
	if u.tips.text != "重新偵測裝置" || !u.tips.byPointer || u.tips.pointer != image.Pt(20, 20) || clicked != 0 {
		t.Fatal("滑鼠提示不可造成點擊", u.tips, clicked)
	}
	r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(20, 20)}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(20, 20)})
	frame()
	if clicked != 1 {
		t.Fatal("提示層不可擋住滑鼠點擊", clicked)
	}
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(180, 80)})
	frame()
	if u.tips.text != "" {
		t.Fatal("滑出後提示未清除")
	}
	r.Source().Execute(key.FocusCmd{Tag: &u.scan})
	frame()
	if u.tips.text != "" || !r.Source().Focused(&u.scan) {
		t.Fatal("保留鍵盤焦點，但不可自動產生底部提示", u.tips)
	}
	r.Queue(key.Event{Name: key.NameReturn, State: key.Press}, key.Event{Name: key.NameReturn, State: key.Release})
	frame()
	if clicked != 2 {
		t.Fatal("Enter 應只啟動一次", clicked)
	}
	enabled = false
	frame()
	if u.tips.text != "" {
		t.Fatal("停用控制項不顯示可操作提示")
	}
	visible = false
	frame()
	if len(u.tips.areas) != 0 || u.tips.text != "" {
		t.Fatal("離開頁面不可保留提示")
	}
}

func TestTooltipPositionStaysInsideWindow(t *testing.T) {
	for _, size := range []image.Point{image.Pt(240, 120), image.Pt(850, 600), image.Pt(1920, 1080)} {
		tip := image.Pt(min(size.X-24, 420), 80)
		for _, p := range []image.Point{{}, {X: size.X - 1}, {Y: size.Y - 1}, size.Sub(image.Pt(1, 1))} {
			for _, byPointer := range []bool{false, true} {
				pos := tooltipPosition(size, tip, p, byPointer, 12)
				if !(image.Rectangle{Min: pos, Max: pos.Add(tip)}).In(image.Rectangle{Max: size}) {
					t.Fatal(size, tip, p, pos)
				}
			}
		}
	}
}

func TestThemeActions(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	for i, mode := range []string{config.ThemeSystem, config.ThemeLight, config.ThemeDark} {
		u.snapshot.Settings.Theme = mode
		u.themeButton.Click()
		frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25)
		if c := s.commands[len(s.commands)-1]; c.Kind != "theme" || c.Text != nextTheme(mode) {
			t.Fatal(c)
		}
		u.themeChoices[i].Click()
		frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25)
		if c := s.commands[len(s.commands)-1]; c.Kind != "theme" || c.Text != mode {
			t.Fatal(c)
		}
	}
	u.page = 6
	frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25)
	r.Source().Execute(key.FocusCmd{Tag: &u.themeButton})
	frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25)
	if u.tips.text != "" || !r.Source().Focused(&u.themeButton) {
		t.Fatal("主題焦點不應產生自動提示", u.tips.text)
	}
}
