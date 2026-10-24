package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/component"
	"gioui.org/x/outlay"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

var (
	iconMenu     = actionIcon(icons.NavigationMenu)
	iconRefresh  = actionIcon(icons.NavigationRefresh)
	iconSearch   = actionIcon(icons.ActionSearch)
	iconSave     = actionIcon(icons.ContentSave)
	iconFolder   = actionIcon(icons.FileFolderOpen)
	iconDelete   = actionIcon(icons.ActionDelete)
	iconAdd      = actionIcon(icons.ContentAdd)
	iconRemove   = actionIcon(icons.ContentRemove)
	iconDone     = actionIcon(icons.ActionDone)
	iconBack     = actionIcon(icons.NavigationArrowBack)
	iconStop     = actionIcon(icons.ActionHighlightOff)
	iconRestore  = actionIcon(icons.ActionRestore)
	iconWarning  = actionIcon(icons.AlertWarning)
	iconObserve  = actionIcon(icons.ActionVisibility)
	iconProtect  = actionIcon(icons.ActionVerifiedUser)
	iconFlag     = actionIcon(icons.ContentFlag)
	iconHistory  = actionIcon(icons.ActionHistory)
	iconExport   = actionIcon(icons.FileFileDownload)
	iconPhone    = actionIcon(icons.HardwareSmartphone)
	iconWeb      = actionIcon(icons.ActionLanguage)
	iconWiFi     = actionIcon(icons.DeviceWiFiTethering)
	iconExpand   = actionIcon(icons.NavigationExpandMore)
	iconCollapse = actionIcon(icons.NavigationExpandLess)
	iconNext     = actionIcon(icons.NavigationChevronRight)
	iconSystem   = actionIcon(icons.DeviceBrightnessAuto)
	iconLight    = actionIcon(icons.ImageBrightness7)
	iconDark     = actionIcon(icons.ImageBrightness2)
	iconInfo     = actionIcon(icons.ActionInfoOutline)
	iconCopy     = actionIcon(icons.ContentContentCopy)
	iconMore     = actionIcon(icons.NavigationMoreHoriz)
)

func actionIcon(data []byte) *widget.Icon {
	i, err := widget.NewIcon(data)
	if err != nil {
		panic(err) // Embedded, fixed Material icons, never external input.
	}
	return i
}

func (u *Window) iconButton(b *widget.Clickable, icon *widget.Icon, description string) layout.Widget {
	return u.iconAction(b, icon, "", description, false, false)
}

func (u *Window) iconPrimary(b *widget.Clickable, icon *widget.Icon, description string) layout.Widget {
	return u.iconAction(b, icon, "", description, true, false)
}

func (u *Window) safety(b *widget.Clickable, icon *widget.Icon, label, description string) layout.Widget {
	return u.iconAction(b, icon, label, description, false, true)
}

func (u *Window) disclosureButton(b *widget.Clickable, open bool, description string) layout.Widget {
	icon := iconExpand
	if open {
		icon = iconCollapse
	}
	return u.iconButton(b, icon, disclosure(open, description))
}

// Official controls own hit testing, keyboard input, ink and disabled states.
func (u *Window) iconAction(b *widget.Clickable, icon *widget.Icon, label, description string, primary, danger bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var d layout.Dimensions
		if label == "" {
			// Never stretch an icon into an editor-sized or full-row target.
			size := min(gtx.Dp(40), gtx.Constraints.Max.X, gtx.Constraints.Max.Y)
			gtx.Constraints = layout.Exact(image.Pt(size, size))
			s := material.IconButton(u.theme, b, icon, description)
			s.Size, s.Inset = 22, layout.UniformInset(9)
			if !primary {
				s.Background, s.Color = color.NRGBA{}, u.theme.Palette.Fg
			}
			border := color.NRGBA{}
			if primary {
				border = u.theme.Palette.ContrastBg
			}
			if gtx.Focused(b) {
				border = u.theme.Palette.Fg
			}
			d = widget.Border{Color: border, Width: 1, CornerRadius: 20}.Layout(gtx, s.Layout)
		} else {
			s := material.ButtonLayout(u.theme, b)
			s.Background, s.CornerRadius = color.NRGBA{}, 6
			if b.Hovered() {
				s.Background = u.colors().selected
			}
			fg, border := u.theme.Palette.Fg, color.NRGBA{}
			if primary {
				s.Background, fg = u.theme.Palette.ContrastBg, u.theme.Palette.ContrastFg
			}
			if danger {
				fg, border = u.colors().danger, u.colors().danger
			}
			if gtx.Focused(b) {
				border = u.theme.Palette.Fg
			}
			d = widget.Border{Color: border, Width: 1, CornerRadius: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					semantic.DescriptionOp(description).Add(gtx.Ops)
					return layout.Inset{Top: 9, Bottom: 9, Left: 10, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
								return icon.Layout(gtx, fg)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Left: 6}.Layout(gtx, u.label(label, 16, fg))
							}))
					})
				})
			})
		}
		tip := label
		if tip == "" {
			tip = shortTooltip(description)
		}
		u.actionTooltip(gtx, b, tip, false)
		return d
	}
}

// Action rows use intrinsic widths and wrap, unlike equal-width data columns.
func (u *Window) actions(widgets ...layout.Widget) layout.Widget {
	return u.actionsAligned(layout.Middle, widgets...)
}

func (u *Window) fieldToolbar(widgets ...layout.Widget) layout.Widget {
	return u.actionsAligned(layout.End, widgets...)
}

func (u *Window) actionsAligned(alignment layout.Alignment, widgets ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		type placed struct {
			size    image.Point
			anchors []*widget.Clickable
		}
		items := make([]placed, len(widgets))
		d := outlay.FlowWrap{Alignment: alignment}.Layout(gtx, len(widgets), func(gtx layout.Context, i int) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, width)
			start := len(u.anchorWrites)
			d := layout.Inset{Right: 8, Bottom: 4}.Layout(gtx, widgets[i])
			items[i] = placed{d.Size, append([]*widget.Clickable(nil), u.anchorWrites[start:]...)}
			return d
		})
		// FlowWrap owns layout; mirror only its offsets for keyboard popup anchors.
		for first, y := 0, 0; first < len(items); {
			end, x, height := first, 0, 0
			for end < len(items) && (end == first || x+items[end].size.X <= width) {
				x += items[end].size.X
				height = max(height, items[end].size.Y)
				end++
			}
			x = 0
			for _, item := range items[first:end] {
				offset := (height - item.size.Y) / 2
				if alignment == layout.End {
					offset = height - item.size.Y
				}
				for _, b := range item.anchors {
					u.popupAnchors[b] = u.popupAnchors[b].Add(image.Pt(x, y+offset))
				}
				x += item.size.X
			}
			y += height
			first = end
		}
		return d
	}
}

type actionTip struct {
	since   time.Time
	hovered bool
	frame   uint64
}

type tooltipState struct {
	areas      map[*widget.Clickable]*actionTip
	frame      uint64
	text       string
	byPointer  bool
	pointer    image.Point
	pointerTag struct{}
}

func (u *Window) beginTooltips(gtx layout.Context) {
	u.tips.frame++
	u.tips.text, u.tips.byPointer = "", false
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &u.tips.pointerTag, Kinds: pointer.Move | pointer.Enter | pointer.Press})
		if !ok {
			break
		}
		if p, ok := e.(pointer.Event); ok {
			u.tips.pointer = p.Position.Round()
		}
	}
}

func (u *Window) actionTooltip(gtx layout.Context, b *widget.Clickable, description string, focusTip bool) {
	if u.tips.areas == nil {
		u.tips.areas = map[*widget.Clickable]*actionTip{}
	}
	t := u.tips.areas[b]
	if t == nil {
		t = &actionTip{}
		u.tips.areas[b] = t
	}
	t.frame = u.tips.frame
	if !gtx.Enabled() {
		t.hovered = false
		return
	}
	// Text safety buttons already explain themselves; a default Cancel focus
	// must not cover the fixed confirmation footer with a redundant overlay.
	if b.Hovered() {
		if !t.hovered {
			t.since, t.hovered = gtx.Now, true
		}
		at := t.since.Add(500 * time.Millisecond)
		if gtx.Now.Before(at) {
			gtx.Execute(op.InvalidateCmd{At: at})
		} else {
			u.tips.text, u.tips.byPointer = description, true
		}
	} else {
		t.hovered = false
	}
}

func (u *Window) layoutTooltip(gtx layout.Context) {
	// Register above controls, passing through so both receive pointer events.
	func() {
		defer pointer.PassOp{}.Push(gtx.Ops).Pop()
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &u.tips.pointerTag)
	}()
	for b, t := range u.tips.areas {
		if t.frame != u.tips.frame {
			delete(u.tips.areas, b)
		}
	}
	if u.tips.text == "" {
		return
	}
	// Render at root level so scroll clips and narrow cells cannot cut the tip.
	size, margin := gtx.Constraints.Max, gtx.Dp(12)
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max = image.Pt(min(gtx.Dp(420), max(0, size.X-2*margin)), max(0, size.Y-2*margin))
	m := op.Record(gtx.Ops)
	tip := component.DesktopTooltip(u.theme, u.tips.text)
	tip.Bg.A, tip.Text.TextSize = 255, unit.Sp(13)
	d := tip.Layout(gtx)
	call := m.Stop()
	defer op.Offset(tooltipPosition(size, d.Size, u.tips.pointer, u.tips.byPointer, margin)).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
}

func tooltipPosition(size, tip, pointer image.Point, byPointer bool, margin int) image.Point {
	x, y := (size.X-tip.X)/2, size.Y-tip.Y-margin
	if byPointer {
		x, y = pointer.X+margin, pointer.Y+2*margin
		if y+tip.Y > size.Y-margin {
			y = pointer.Y - tip.Y - margin
		}
	}
	return image.Pt(max(margin, min(x, size.X-tip.X-margin)), max(margin, min(y, size.Y-tip.Y-margin)))
}
