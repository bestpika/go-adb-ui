package ui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/component"
)

func (u *Window) bounded(width unit.Dp, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(width))
		gtx.Constraints.Min.X = 0
		return w(gtx)
	}
}

func (u *Window) shortButton(b *widget.Clickable, label string, danger bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		// 保留工具列的操作高度，但不隨表格資料列一起撐高。
		gtx.Constraints.Min.Y = min(gtx.Constraints.Min.Y, gtx.Dp(40))
		s := material.Button(u.theme, b, label)
		s.TextSize = 16
		s.Inset = layout.Inset{Top: 9, Bottom: 9, Left: 12, Right: 12}
		s.Background = color.NRGBA{}
		if b.Hovered() {
			s.Background = u.colors().selected
		}
		s.Color = u.theme.Palette.Fg
		border := color.NRGBA{}
		if danger {
			s.Color = u.colors().danger
			border = u.colors().danger
		}
		if gtx.Focused(b) {
			border = u.theme.Palette.Fg
		}
		return widget.Border{Color: border, Width: 1, CornerRadius: 6}.Layout(gtx, s.Layout)
	}
}

type desktopColumn struct {
	minWidth unit.Dp
	weight   int
}

func desktopColumnWidth(gtx layout.Context, constraint int, columns []desktopColumn, index int) int {
	base, totalWeight, priorWeight := 0, 0, 0
	for i, column := range columns {
		base += gtx.Dp(column.minWidth)
		totalWeight += column.weight
		if i < index {
			priorWeight += column.weight
		}
	}
	column := columns[index]
	width := gtx.Dp(column.minWidth)
	if column.weight > 0 && totalWeight > 0 {
		// constraint 是 Gio 扣除捲軸後的實際視埠；以累計比例分配整數餘數。
		extra := max(0, constraint-base)
		width += extra*(priorWeight+column.weight)/totalWeight - extra*priorWeight/totalWeight
	}
	return width
}

// 桌面欄位保留最小寬度與固定操作位置，僅在空間確實不足時橫向捲動。
func (u *Window) desktopContent(gtx layout.Context, header []layout.Widget, state *component.GridState, count int, columns []desktopColumn, cell func(layout.Context, int, int) layout.Dimensions) layout.Dimensions {
	return layout.Inset{Top: 8, Bottom: 12, Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		origin := u.pageOrigin.Add(image.Pt(gtx.Dp(16), gtx.Dp(8)))
		headerHeight := 0
		heights := make([]int, len(header))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				// 正常桌面完整顯示工具列；小窗或大量警示才需要獨立捲動。
				gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y-gtx.Dp(116), max(gtx.Constraints.Max.Y/2, gtx.Dp(300)))
				gtx.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y)
				gtx.Constraints.Min.Y = 0
				d := material.List(u.theme, &u.toolbarList).Layout(gtx, len(header), func(gtx layout.Context, i int) layout.Dimensions {
					y := -u.toolbarList.Position.Offset
					for j := u.toolbarList.Position.First; j < i; j++ {
						y += heights[j]
					}
					u.anchorOrigin = origin.Add(image.Pt(0, y))
					d := layout.Inset{Bottom: 4}.Layout(gtx, header[i])
					heights[i] = d.Size.Y
					return d
				})
				headerHeight = d.Size.Y
				return d
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				table := component.Table(u.theme, state)
				viewport := gtx.Constraints.Max.X - gtx.Dp(table.VScrollbarStyle.Width())
				dim := func(axis layout.Axis, index, constraint int) int {
					if axis == layout.Vertical {
						if index == 0 {
							return gtx.Dp(44)
						}
						return gtx.Dp(72)
					}
					return desktopColumnWidth(gtx, constraint, columns, index)
				}
				wrapped := func(gtx layout.Context, row, col int) layout.Dimensions {
					x := -state.Horizontal.Offset
					for c := state.Horizontal.First; c < col; c++ {
						x += desktopColumnWidth(gtx, viewport, columns, c)
					}
					u.anchorOrigin = origin.Add(image.Pt(x, headerHeight+gtx.Dp(44)+(row-state.Vertical.First)*gtx.Dp(72)-state.Vertical.Offset))
					defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
					paint.FillShape(gtx.Ops, u.colors().border, clip.Rect(image.Rect(0, gtx.Constraints.Max.Y-1, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)).Op())
					return layout.Inset{Top: 6, Bottom: 6, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return cell(gtx, row, col) })
					})
				}
				return table.Layout(gtx, count, len(columns), dim, func(gtx layout.Context, col int) layout.Dimensions { return wrapped(gtx, -1, col) }, wrapped)
			}), layout.Rigid(u.tableFooter))
	})
}

func (u *Window) tableFooter(gtx layout.Context) layout.Dimensions {
	if u.page == appsPage {
		return u.installedFooter(u.current())(gtx)
	}
	if u.page == externalPage {
		t := u.externalView(u.current())
		rows := []layout.Widget{u.note(fmt.Sprintf("已載入 %d 筆紀錄", len(t.Events)))}
		if t.More {
			rows = append(rows, u.button(&u.traceNext, "較早紀錄"))
		}
		return u.actions(rows...)(gtx)
	}
	return layout.Dimensions{}
}
