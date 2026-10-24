package ui

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Labelled fields and unlabelled actions share a 40 dp control row. FlowWrap
// aligns that row, rather than centring a button against a label plus an input.
func (u *Window) toolbarItem(label string, width unit.Dp, control layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if width > 0 {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(width))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
		}
		y := 0
		var children []layout.FlexChild
		if label != "" {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := u.singleLine(label, 14)(gtx)
				y = d.Size.Y + gtx.Dp(6)
				return d
			}), layout.Rigid(layout.Spacer{Height: 6}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = gtx.Dp(40), gtx.Dp(40)
			start := len(u.anchorWrites)
			d := control(gtx)
			for _, b := range u.anchorWrites[start:] {
				u.popupAnchors[b] = u.popupAnchors[b].Add(image.Pt(0, y))
			}
			return d
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *Window) toolbarEditor(e *widget.Editor, label, placeholder string, width unit.Dp) layout.Widget {
	return u.toolbarItem(label, width, u.toolbarInput(e, label, placeholder))
}

func (u *Window) toolbarCheck(b *widget.Bool, label string) layout.Widget {
	return u.toolbarItem("", 0, func(gtx layout.Context) layout.Dimensions {
		// CheckBox 的文字不可繼承整列最小高度，否則字形仍會靠上。
		// 以 30 dp 圖示及官方留白形成完整 40 dp 點擊區。
		gtx.Constraints.Min.Y = 0
		style := material.CheckBox(u.theme, b, label)
		style.Size = 30
		style.TextSize = 16
		return style.Layout(gtx)
	})
}

func (u *Window) toolbarInput(e *widget.Editor, label, placeholder string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		border := u.colors().border
		if gtx.Focused(e) {
			border = u.theme.Palette.Fg
		}
		return widget.Border{Color: border, Width: 1, CornerRadius: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.DescriptionOp(label).Add(gtx.Ops)
			return layout.UniformInset(8).Layout(gtx, material.Editor(u.theme, e, placeholder).Layout)
		})
	}
}

func (u *Window) historyHoursField() layout.Widget {
	return u.toolbarItem("最近時段", 132, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.toolbarInput(&u.traceHours, "最近時段", "1 至 8760")),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8}.Layout(gtx, u.label("小時", 14, u.colors().muted))
			}))
	})
}
