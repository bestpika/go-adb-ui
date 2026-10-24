package ui

import (
	"image"
	"testing"

	"gioui.org/io/input"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
)

func TestFieldToolbarAlignsControlsAndWrapsWholeFields(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		for _, width := range []int{1100, 360} {
			u := layoutFixture()
			var ops op.Ops
			gtx := layout.Context{Ops: &ops, Constraints: layout.Constraints{Max: image.Pt(int(float32(width)*scale), 1000)}, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
			var buttons [3]widget.Clickable
			labels := []string{"搜尋 App", "PSS 用量下限", ""}
			fields := make([]layout.Widget, len(buttons))
			for i := range buttons {
				i := i
				fields[i] = u.toolbarItem(labels[i], 200, func(gtx layout.Context) layout.Dimensions {
					d := u.shortButton(&buttons[i], "操作", false)(gtx)
					u.recordPopupAnchor(&buttons[i], image.Rectangle{Max: d.Size})
					return d
				})
			}
			u.fieldToolbar(fields...)(gtx)
			first := u.popupAnchors[&buttons[0]]
			for i := range buttons {
				r := u.popupAnchors[&buttons[i]]
				if r.Dy() != gtx.Dp(40) || r.Dx() != gtx.Dp(200) || !r.In(image.Rect(0, 0, gtx.Constraints.Max.X, 1000)) {
					t.Fatalf("縮放 %v、寬 %d：欄位 %d 被壓縮或越界：%v", scale, width, i, r)
				}
				if width == 1100 && r.Max.Y != first.Max.Y {
					t.Fatalf("縮放 %v：帶標籤與無標籤控制未對齊：%v、%v", scale, first, r)
				}
				if width == 360 && i > 0 && r.Min.Y <= u.popupAnchors[&buttons[i-1]].Max.Y {
					t.Fatalf("縮放 %v：窄窗未將整個欄位換列：%v", scale, r)
				}
			}
		}
	}
}

func TestPageFieldToolbarsHaveSingleLineLabelsAndAlignedButtons(t *testing.T) {
	for _, page := range []int{appsPage, externalPage} {
		u := layoutFixture()
		fixtureRoute(u, page)
		if page == externalPage {
			u.showHome()
			u.page = externalPage
		}
		var router input.Router
		var ops op.Ops
		for range 2 {
			frameLayout(u, &router, &ops, image.Pt(1920, 1000), 1.25)
		}
		labels := workspaceLabels(&router)
		buttonLabels := []string{"MB ▾", "全部 App", "非系統", "系統", "僅執行中", "僅有用量", "清除篩選"}
		fieldLabels := []string{"搜尋 App", "PSS 用量下限", "單位"}
		if page == externalPage {
			buttonLabels = []string{"1 小時", "6 小時", "24 小時", "7 天", "查詢本機歷史"}
			fieldLabels = []string{"最近時段", "搜尋來源、網址或目標"}
		}
		first := labels[buttonLabels[0]]
		for _, label := range buttonLabels {
			r := labels[label]
			if r.Empty() || r.Dy() != 50 || r.Min.Y != first.Min.Y || r.Max.Y != first.Max.Y {
				t.Fatalf("頁 %d：控制 %q 未同高對齊：%v，基準 %v", page, label, r, first)
			}
		}
		for _, label := range fieldLabels {
			r := labels[label]
			var measure op.Ops
			gtx := layout.Context{Ops: &measure, Constraints: layout.Constraints{Max: image.Pt(3000, 500)}, Metric: unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25}}
			text := u.singleLine(label, 14)(gtx)
			// Label 語意範圍可能是整個欄位；以字形尺寸及實際頂點驗證。
			if r.Empty() || text.Size.X > r.Dx() || r.Min.Y+text.Size.Y+gtx.Dp(6) != first.Min.Y {
				t.Fatalf("頁 %d：標籤 %q 換行或與控制重疊：%v，控制 %v", page, label, r, first)
			}
		}
		if u.toolbarList.Position.First != 0 || u.toolbarList.Position.Offset != 0 {
			t.Fatal("正常桌面工具列不應需要捲動", page, u.toolbarList.Position)
		}
	}
}

func TestToolbarCheckboxCentersTextWithinFullHeightTarget(t *testing.T) {
	for _, scale := range []float32{1, 1.25, 1.5, 2} {
		u := layoutFixture()
		fixtureRoute(u, appsPage)
		var router input.Router
		var ops op.Ops
		for range 2 {
			frameLayout(u, &router, &ops, image.Pt(1920, 1000), scale)
		}
		labels := workspaceLabels(&router)
		for _, label := range []string{"僅執行中", "僅有用量"} {
			var textBounds image.Rectangle
			for _, node := range router.AppendSemantics(nil) {
				if node.Desc.Label == label && node.Desc.Class != semantic.CheckBox {
					textBounds = node.Desc.Bounds
				}
			}
			var measure op.Ops
			gtx := layout.Context{Ops: &measure, Constraints: layout.Constraints{Max: image.Pt(3000, 500)}, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
			text := u.singleLine(label, 16)(gtx)
			target := labels[label]
			textCenter := textBounds.Min.Y + text.Size.Y/2
			targetCenter := target.Min.Y + target.Dy()/2
			if textBounds.Empty() || target.Dy() != gtx.Dp(40) || textCenter < targetCenter-2 || textCenter > targetCenter+2 {
				t.Fatalf("縮放 %v：%q 文字未置中於 40 dp 點擊區：文字 %v、高 %d，控制 %v", scale, label, textBounds, text.Size.Y, target)
			}
		}
	}
}
