package ui

import (
	"image"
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
	"gioui.org/widget"
)

func choiceLabels(nodes []input.SemanticNode) map[string]image.Rectangle {
	result := make(map[string]image.Rectangle)
	var visit func([]input.SemanticNode)
	visit = func(nodes []input.SemanticNode) {
		for _, node := range nodes {
			if node.Desc.Label != "" {
				result[node.Desc.Label] = node.Desc.Bounds
			}
			visit(node.Children)
		}
	}
	visit(nodes)
	return result
}

func TestChoiceStateKeepsGeometry(t *testing.T) {
	labels := append(append([]string{}, pages...), "跟隨系統", "規則設定", "24 小時", strings.Repeat("很長的裝置名稱 Android ", 4))
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, dark := range []bool{false, true} {
			for _, width := range []int{140, 188, 600} {
				for _, label := range labels {
					u := layoutFixture()
					u.snapshot.Settings.Dark = dark
					u.applyTheme()
					var b widget.Clickable
					var r input.Router
					var ops op.Ops
					frame := func(selected bool) (layout.Dimensions, image.Rectangle) {
						ops.Reset()
						gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Now: time.Now()}
						gtx.Constraints.Max = image.Pt(gtx.Dp(unit.Dp(width)), gtx.Dp(1600))
						d := u.choice(&b, label, selected)(gtx)
						r.Frame(&ops)
						bounds, ok := choiceLabels(r.AppendSemantics(nil))[label]
						if !ok {
							t.Fatalf("選項文字改變：%q", label)
						}
						return d, bounds
					}
					want, bounds := frame(false)
					for _, state := range []string{"selected", "hover", "pressed", "focus", "unselected"} {
						switch state {
						case "hover":
							r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(5, 5)})
						case "pressed":
							r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(5, 5)})
						case "focus":
							r.Queue(pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(5, 5)})
							r.Source().Execute(key.FocusCmd{Tag: &b})
						}
						got, rect := frame(state != "unselected")
						if got != want || rect != bounds {
							t.Fatalf("%q scale=%v dark=%v width=%d state=%s：尺寸 %v/%v，文字位置 %v/%v", label, scale, dark, width, state, got, want, rect, bounds)
						}
					}
				}
			}
		}
	}
}

func TestNavigationSelectionDoesNotMoveItems(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		u := layoutFixture()
		u.activeTab = "fixture-usb-0"
		u.applyTheme()
		var ops op.Ops
		var r input.Router
		var want map[string]image.Rectangle
		for _, page := range []int{0, appsPage, 2, 3, 4} {
			u.page = page
			ops.Reset()
			gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Now: time.Now()}
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(212), gtx.Dp(900)))
			u.navigation(gtx)
			r.Frame(&ops)
			got := choiceLabels(r.AppendSemantics(nil))
			if page == 0 {
				want = got
			}
			for _, index := range []int{0, appsPage, 2, 3, 4} {
				label := pages[index]
				if rect, ok := got[label]; !ok || rect != want[label] {
					t.Fatalf("切至 %q 後 %q 位移 scale=%v：%v/%v", pages[page], label, scale, rect, want[label])
				}
			}
		}
	}
}
