package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// Shared compositions of official Gio widgets; only charts are custom drawn.
type palette struct {
	background, surface, sidebar, selected, border, muted, danger, warning color.NRGBA
}

func rgb(r, g, b uint8) color.NRGBA { return color.NRGBA{R: r, G: g, B: b, A: 255} }

func (u *Window) colors() palette {
	if u.snapshot.Settings.Dark {
		return palette{rgb(25, 27, 33), rgb(33, 36, 43), rgb(29, 31, 38), rgb(60, 53, 87), rgb(80, 84, 97), rgb(181, 187, 201), rgb(255, 156, 160), rgb(246, 202, 119)}
	}
	return palette{rgb(247, 248, 251), rgb(255, 255, 255), rgb(238, 240, 245), rgb(229, 224, 247), rgb(202, 206, 217), rgb(88, 96, 112), rgb(170, 35, 48), rgb(128, 79, 0)}
}

func (u *Window) applyTheme() {
	u.theme.Palette.Bg = u.colors().background
	u.theme.Palette.Fg = rgb(35, 40, 51)
	if u.snapshot.Settings.Dark {
		u.theme.Palette.Fg = rgb(237, 239, 245)
	}
	u.theme.Palette.ContrastBg = rgb(91, 72, 167)
	u.theme.Palette.ContrastFg = rgb(255, 255, 255)
	u.theme.TextSize = 16
}

func (u *Window) label(s string, size unit.Sp, col color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Body1(u.theme, s)
		l.TextSize, l.Color, l.Font.Weight = size, col, font.Normal
		return l.Layout(gtx)
	}
}

func (u *Window) text(s string) layout.Widget {
	return u.settingWidth(u.label(s, 16, u.theme.Palette.Fg))
}

func (u *Window) note(s string) layout.Widget {
	return u.settingWidth(u.label(s, 14, u.colors().muted))
}

// Keep reading and editing comfortable without shrinking the list's viewport.
func (u *Window) settingWidth(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.page >= 5 && u.page <= 8 || u.page == appearancePage || u.page == githubPage {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(920))
			gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
		}
		return w(gtx)
	}
}

func (u *Window) heading(s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 12, Bottom: 4}.Layout(gtx, u.label(s, 18, u.theme.Palette.Fg))
	}
}

func (u *Window) choice(b *widget.Clickable, s string, selected bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		style := material.ButtonLayout(u.theme, b)
		style.Background = color.NRGBA{}
		style.CornerRadius = 6
		if selected {
			style.Background = u.colors().selected
		}
		border := color.NRGBA{}
		if gtx.Focused(b) {
			border = u.theme.Palette.Fg
		}
		return widget.Border{Color: border, Width: 1, CornerRadius: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return style.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.SelectedOp(selected).Add(gtx.Ops)
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					// Reserve the same icon slot in every state. A text arrow can
					// select a fallback font and change the label's line metrics.
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Sp(20)))
							slot := gtx.Constraints.Min
							if selected {
								layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									size := gtx.Dp(16)
									gtx.Constraints = layout.Exact(image.Pt(size, size))
									return iconNext.Layout(gtx, u.theme.Palette.Fg)
								})
							}
							return layout.Dimensions{Size: slot}
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.Y = max(gtx.Constraints.Min.Y, gtx.Sp(20))
							return layout.W.Layout(gtx, u.text(s))
						}))
				})
			})
		})
	}
}

// A responsive row: narrow content stacks instead of shrinking text or controls.
func (u *Window) columns(widgets ...layout.Widget) layout.Widget {
	return u.responsiveRow(260, layout.Start, widgets...)
}

func (u *Window) controls(widgets ...layout.Widget) layout.Widget {
	return u.responsiveRow(140, layout.Middle, widgets...)
}

func (u *Window) fields(field, action layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X < gtx.Dp(400) {
			return u.stack(field, action)(gtx)
		}
		return layout.Flex{Alignment: layout.End}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Inset{Right: 12}.Layout(gtx, field) }),
			layout.Rigid(action))
	}
}

func (u *Window) responsiveRow(minWidth int, alignment layout.Alignment, widgets ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if len(widgets) == 0 {
			return layout.Dimensions{}
		}
		count := max(1, min(len(widgets), (gtx.Constraints.Max.X+gtx.Dp(12))/gtx.Dp(unit.Dp(minWidth+12))))
		var rows []layout.FlexChild
		for start := 0; start < len(widgets); start += count {
			end := min(start+count, len(widgets))
			group := widgets[start:end]
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				var children []layout.FlexChild
				for i, w := range group {
					right := unit.Dp(0)
					if i < count-1 {
						right = 12
					}
					children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Inset{Right: right}.Layout(gtx, w) }))
				}
				for i := len(group); i < count; i++ {
					children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: gtx.Constraints.Min} }))
				}
				return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: alignment}.Layout(gtx, children...)
				})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
}

func (u *Window) stack(widgets ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		y := 0
		children := make([]layout.FlexChild, 0, len(widgets))
		for i, w := range widgets {
			bottom := unit.Dp(0)
			if i < len(widgets)-1 {
				bottom = 8
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				previous := u.anchorOrigin
				u.anchorOrigin = previous.Add(image.Pt(0, y))
				d := layout.Inset{Bottom: bottom}.Layout(gtx, w)
				y += d.Size.Y
				u.anchorOrigin = previous
				return d
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *Window) card(widgets ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			paint.FillShape(gtx.Ops, u.colors().surface, clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(8)).Op(gtx.Ops))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, func(gtx layout.Context) layout.Dimensions {
			return widget.Border{Color: u.colors().border, Width: 1, CornerRadius: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(16).Layout(gtx, u.stack(widgets...))
			})
		})
	}
}

// 一般資訊以細分隔與留白分區；風險、故障與復原仍使用醒目卡片。
func (u *Window) section(widgets ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		previous := u.anchorOrigin
		u.anchorOrigin = previous.Add(image.Pt(gtx.Dp(8), gtx.Dp(12)))
		defer func() { u.anchorOrigin = previous }()
		paint.FillShape(gtx.Ops, u.colors().border, clip.Rect(image.Rect(0, 0, gtx.Constraints.Max.X, 1)).Op())
		return layout.Inset{Top: 12, Bottom: 8, Left: 8, Right: 8}.Layout(gtx, u.stack(widgets...))
	}
}

func (u *Window) editor(e *widget.Editor, label, placeholder string) layout.Widget {
	input := func(gtx layout.Context) layout.Dimensions {
		border := u.colors().border
		if gtx.Focused(e) {
			border = u.theme.Palette.Fg
		}
		return widget.Border{Color: border, Width: 1, CornerRadius: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.DescriptionOp(label).Add(gtx.Ops)
			return layout.UniformInset(10).Layout(gtx, material.Editor(u.theme, e, placeholder).Layout)
		})
	}
	return u.settingWidth(func(gtx layout.Context) layout.Dimensions {
		if (u.page >= 5 && u.page <= 8 || u.page == appearancePage || u.page == githubPage) && (!u.modalOpen() || u.renderingBackground) {
			return u.formRow(label, input)(gtx)
		}
		return u.stack(u.note(label), input)(gtx)
	})
}

// 持續設定採左標籤／右欄位；空間不足時整組重排。工具列仍用單行上標籤。
func (u *Window) formRow(label string, control layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X < gtx.Dp(420) {
			return u.stack(u.note(label), control)(gtx)
		}
		labelWidth := gtx.Constraints.Max.X / 4
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = labelWidth, labelWidth
				return layout.Inset{Right: 12}.Layout(gtx, u.note(label))
			}), layout.Flexed(1, control))
	}
}

func (u *Window) metric(title, value, detail string) layout.Widget {
	var rows []layout.Widget
	if title != "" {
		rows = append(rows, u.note(title))
	}
	rows = append(rows, u.label(value, 24, u.theme.Palette.Fg))
	if detail != "" {
		rows = append(rows, u.note(detail))
	}
	return u.stack(rows...)
}

func (u *Window) numeric(s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Body1(u.theme, s)
		l.Alignment = text.End
		return l.Layout(gtx)
	}
}

func (u *Window) tableRow(name, value, status layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X < gtx.Dp(480) {
			return u.stack(name, u.columns(value, status))(gtx)
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(.56, func(gtx layout.Context) layout.Dimensions { return layout.Inset{Right: 12}.Layout(gtx, name) }),
			layout.Flexed(.24, func(gtx layout.Context) layout.Dimensions { return layout.Inset{Right: 16}.Layout(gtx, value) }),
			layout.Flexed(.20, status))
	}
}
