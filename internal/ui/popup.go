package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/x/component"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

type popupState struct {
	outside, surface widget.Clickable
	anchor           image.Rectangle
	bounds           image.Rectangle
	focusPending     bool
}

func (u *Window) recordPopupAnchor(b *widget.Clickable, rect image.Rectangle) {
	if u.popupAnchors == nil {
		u.popupAnchors = map[*widget.Clickable]image.Rectangle{}
	}
	u.popupAnchors[b] = rect.Add(u.anchorOrigin)
	u.anchorWrites = append(u.anchorWrites, b)
}

func (u *Window) beginPopup(b *widget.Clickable) {
	u.popup.anchor = u.popupAnchors[b]
	u.popup.focusPending = true
	u.modalReturnFocus = nil
}

// Popup keyboard navigation supplements the official MenuItem activation.
func (u *Window) popupKeys(gtx layout.Context, buttons []*widget.Clickable, search *widget.Editor, list *layout.List, rows []int) {
	if len(buttons) == 0 {
		return
	}
	if u.popup.focusPending {
		if search != nil {
			if gtx.Source.Focused(search) {
				u.popup.focusPending = false
			} else {
				gtx.Execute(key.FocusCmd{Tag: search})
			}
		} else {
			if gtx.Source.Focused(buttons[0]) {
				u.popup.focusPending = false
			} else {
				gtx.Execute(key.FocusCmd{Tag: buttons[0]})
			}
		}
	}
	for i, b := range buttons {
		for {
			e, ok := gtx.Event(key.Filter{Focus: b, Name: key.NameUpArrow}, key.Filter{Focus: b, Name: key.NameDownArrow}, key.Filter{Focus: b, Name: key.NameHome}, key.Filter{Focus: b, Name: key.NameEnd})
			if !ok {
				break
			}
			if e, ok := e.(key.Event); ok && e.State == key.Press {
				next := i
				switch e.Name {
				case key.NameUpArrow:
					next = (i + len(buttons) - 1) % len(buttons)
				case key.NameDownArrow:
					next = (i + 1) % len(buttons)
				case key.NameHome:
					next = 0
				case key.NameEnd:
					next = len(buttons) - 1
				}
				gtx.Execute(key.FocusCmd{Tag: buttons[next]})
				row := next
				if len(rows) == len(buttons) {
					row = rows[next]
				}
				if row < list.Position.First || row >= list.Position.First+list.Position.Count-1 {
					list.ScrollTo(row)
				}
			}
		}
	}
	if search != nil {
		if e, ok := gtx.Event(key.Filter{Focus: search, Name: key.NameDownArrow}); ok {
			if e, ok := e.(key.Event); ok && e.State == key.Press {
				list.ScrollTo(0)
				gtx.Execute(key.FocusCmd{Tag: buttons[0]})
			}
		}
	}
}

func popupPosition(full, size image.Point, anchor image.Rectangle, margin int) image.Point {
	x, y := anchor.Min.X, anchor.Max.Y
	if y+size.Y > full.Y-margin && anchor.Min.Y-size.Y >= margin {
		y = anchor.Min.Y - size.Y
	}
	return image.Pt(max(margin, min(x, full.X-size.X-margin)), max(margin, min(y, full.Y-size.Y-margin)))
}

// The transparent scrim covers only the workspace, never the safety header.
func (u *Window) popupOverlay(gtx layout.Context, width unit.Dp, panel layout.Widget) layout.Dimensions {
	full := gtx.Constraints.Max
	u.frozenBody(gtx)
	gtx.Constraints = layout.Exact(full)
	u.popup.outside.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: full} })
	gtx.Constraints.Min = image.Point{}
	gtx.Constraints.Max = image.Pt(max(0, min(gtx.Dp(width), full.X-gtx.Dp(16))), max(0, full.Y-gtx.Dp(16)))
	m := op.Record(gtx.Ops)
	d := u.popup.surface.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return widget.Border{Color: u.colors().border, Width: 1, CornerRadius: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Stack{}.Layout(gtx, layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Min
				paint.FillShape(gtx.Ops, u.colors().surface, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(4)).Op(gtx.Ops))
				return layout.Dimensions{Size: size}
			}), layout.Stacked(panel))
		})
	})
	call := m.Stop()
	position := popupPosition(full, d.Size, u.popup.anchor, gtx.Dp(8))
	u.popup.bounds = image.Rectangle{Min: position, Max: position.Add(d.Size)}
	defer op.Offset(position).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: full}
}

func (u *Window) closeInlinePopup() {
	if u.deviceUI == nil {
		return
	}
	if u.installedUnit.open {
		u.installedUnit.open = false
		u.modalReturnFocus = &u.installedUnit.toggle
	}
	if u.traceScopeOpen {
		u.traceScopeOpen = false
		u.modalReturnFocus = &u.traceScopeToggle
	}
}

func (u *Window) scopeButtonKey(b *widget.Clickable) string {
	for k, option := range u.traceScopeButtons {
		if option == b {
			return k
		}
	}
	return ""
}

func (u *Window) scopeMenuPanel(gtx layout.Context) layout.Dimensions {
	u.traceScopeSearch.SingleLine = true
	u.traceScopeMenu.OptionList.Axis = layout.Vertical
	options := []func(layout.Context) layout.Dimensions{component.MenuItem(u.theme, &u.traceCurrent, "全部裝置").Layout}
	query := strings.ToLower(strings.TrimSpace(u.traceScopeSearch.Text()))
	for _, s := range u.snapshot.Features.Scopes {
		label := fmt.Sprintf("%s · 使用者 %d", s.Device, s.User)
		if query != "" && !strings.Contains(strings.ToLower(label), query) {
			continue
		}
		k := application.TraceHistoryKey(s.Device, s.User)
		if u.traceScopeButtons[k] == nil {
			u.traceScopeButtons[k] = new(widget.Clickable)
		}
		options = append(options, component.MenuItem(u.theme, u.traceScopeButtons[k], label).Layout)
	}
	u.traceScopeMenu.Options = options
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(8).Layout(gtx, u.editor(&u.traceScopeSearch, "搜尋已保存裝置", "裝置識別碼或使用者"))
		}),
		layout.Rigid(component.Menu(u.theme, &u.traceScopeMenu).Layout))
}

func (u *Window) updateInlinePopup(gtx layout.Context) {
	if u.popup.outside.Clicked(gtx) {
		u.closeInlinePopup()
		return
	}
	for u.popup.surface.Clicked(gtx) {
	}
	if u.installedUnit.open {
		u.popupKeys(gtx, []*widget.Clickable{&u.installedUnit.kb, &u.installedUnit.mb}, nil, &u.installedUnit.menu.OptionList, nil)
		u.installedUnit.update(gtx)
		return
	}
	if u.traceScopeOpen {
		if u.activeTab != "" || u.page != externalPage {
			u.closeInlinePopup()
			return
		}
		buttons := []*widget.Clickable{&u.traceCurrent}
		query := strings.ToLower(strings.TrimSpace(u.traceScopeSearch.Text()))
		for _, s := range u.snapshot.Features.Scopes {
			k := application.TraceHistoryKey(s.Device, s.User)
			if b := u.traceScopeButtons[k]; b != nil && (query == "" || strings.Contains(strings.ToLower(fmt.Sprintf("%s · 使用者 %d", s.Device, s.User)), query)) {
				buttons = append(buttons, b)
				if b.Clicked(gtx) {
					u.traceScope = k
					u.closeInlinePopup()
					u.queryTraceHistory(false)
					return
				}
			}
		}
		u.popupKeys(gtx, buttons, &u.traceScopeSearch, &u.traceScopeMenu.OptionList, nil)
		if u.traceCurrent.Clicked(gtx) {
			u.traceScope = ""
			u.closeInlinePopup()
			u.queryTraceHistory(false)
			return
		}
		if u.traceScopeToggle.Clicked(gtx) {
			u.closeInlinePopup()
		}
	}
}
