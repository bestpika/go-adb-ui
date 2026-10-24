package ui

import (
	"image"
	"image/color"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func navigationIcon(page int) *widget.Icon {
	switch page {
	case 0:
		return iconPhone
	case appsPage:
		return iconObserve
	case storePage:
		return iconStop
	case playStorePage:
		return iconWeb
	case 4:
		return iconProtect
	case 3:
		return iconWarning
	case 2, externalPage:
		return iconHistory
	case catalogPage:
		return iconCopy
	case 5:
		return iconWiFi
	case 6:
		return iconFolder
	case 7:
		return iconSystem
	case appearancePage:
		return iconLight
	case githubPage:
		return iconWeb
	default:
		return iconInfo
	}
}

func (u *Window) navigationChoice(page int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		b := &u.nav[page]
		selected := u.page == page
		s := material.ButtonLayout(u.theme, b)
		s.Background = color.NRGBA{}
		if selected || b.Hovered() {
			s.Background = u.colors().selected
		}
		s.CornerRadius = 4
		border := color.NRGBA{}
		if gtx.Focused(b) {
			border = u.theme.Palette.Fg
		}
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return widget.Border{Color: border, Width: 1, CornerRadius: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return s.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.SelectedOp(selected).Add(gtx.Ops)
				return layout.Inset{Left: 8, Right: 8, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = max(gtx.Constraints.Min.Y, gtx.Dp(24))
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
							return navigationIcon(page).Layout(gtx, u.theme.Palette.Fg)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								l := material.Body1(u.theme, pages[page])
								l.TextSize, l.MaxLines = 16, 1
								return l.Layout(gtx)
							})
						}))
				})
			})
		})
	}
}

// 分頁與篩選採低彩選取及底線，與一般按鈕、表格排序分開。
func (u *Window) tabStyle(b *widget.Clickable, label string, selected bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		s := material.Button(u.theme, b, label)
		s.TextSize, s.Color, s.Background = 16, u.theme.Palette.Fg, color.NRGBA{}
		s.Inset = layout.Inset{Top: 10, Bottom: 8, Left: 12, Right: 12}
		if selected || b.Hovered() {
			s.Background = u.colors().selected
		}
		border := color.NRGBA{}
		if gtx.Focused(b) {
			border = u.theme.Palette.Fg
		}
		d := widget.Border{Color: border, Width: 1, CornerRadius: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(selected).Add(gtx.Ops)
			return s.Layout(gtx)
		})
		if selected {
			paint.FillShape(gtx.Ops, u.theme.Palette.ContrastBg, clip.Rect(image.Rect(0, d.Size.Y-gtx.Dp(2), d.Size.X, d.Size.Y)).Op())
		}
		return d
	}
}
