package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/component"
)

// 主要操作永遠常駐；次要操作依實際可用寬度收進同一個貼附選單。
type barAction struct {
	button          *widget.Clickable
	icon            *widget.Icon
	label           string
	primary, danger bool
	enabled         func() bool
}

type actionBarState struct {
	toggle             widget.Clickable
	menu               component.MenuState
	hidden             []barAction
	owner              *deviceUI
	page               int
	serial, connection string
}

func (u *Window) actionBar(id string, required, secondary []barAction) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.actionBars == nil {
			u.actionBars = map[string]*actionBarState{}
		}
		stateKey := u.activeTab + "/" + id
		s := u.actionBars[stateKey]
		if s == nil {
			s = new(actionBarState)
			u.actionBars[stateKey] = s
		}
		remaining := gtx.Constraints.Max.X
		width := func(a barAction) int {
			m := op.Record(gtx.Ops)
			measure := gtx
			measure.Constraints.Min = image.Point{}
			measure.Constraints.Max.X = 1000000
			l := material.Body1(u.theme, a.label)
			l.TextSize = 16
			d := l.Layout(measure)
			m.Stop()
			return d.Size.X + gtx.Dp(58)
		}
		widgets := []layout.Widget{}
		appendAction := func(a barAction) {
			widgets = append(widgets, func(gtx layout.Context) layout.Dimensions {
				if a.enabled != nil && !a.enabled() {
					gtx = gtx.Disabled()
				}
				return u.iconAction(a.button, a.icon, a.label, a.label, a.primary, a.danger)(gtx)
			})
		}
		for _, a := range required {
			remaining -= width(a)
			appendAction(a)
		}
		total := 0
		for _, a := range secondary {
			total += width(a)
		}
		if total > remaining {
			remaining -= gtx.Dp(48)
		}
		hidden := []barAction{}
		for _, a := range secondary {
			w := width(a)
			if len(hidden) == 0 && w <= remaining {
				appendAction(a)
				remaining -= w
			} else {
				hidden = append(hidden, a)
			}
		}
		if u.actionMenu != s {
			v := u.current()
			s.owner, s.page, s.serial, s.connection = u.deviceUI, u.page, v.Serial, v.Connection
			s.hidden = hidden
		}
		if len(hidden) > 0 {
			widgets = append(widgets, func(gtx layout.Context) layout.Dimensions {
				d := u.iconButton(&s.toggle, iconMore, "更多次要操作")(gtx)
				u.recordPopupAnchor(&s.toggle, image.Rectangle{Max: d.Size})
				return d
			})
		}
		return u.actions(widgets...)(gtx)
	}
}

func (u *Window) actionMenuAllows(b *widget.Clickable) bool {
	if u.actionMenu == nil || u.confirmationKey() != "" || u.snapshot.Closing != nil {
		return false
	}
	for _, a := range u.actionMenu.hidden {
		if a.button == b {
			return true
		}
	}
	return false
}

func (u *Window) updateActionBarTriggers(gtx layout.Context) bool {
	v := u.current()
	for _, s := range u.actionBars {
		if s.toggle.Clicked(gtx) && s.owner == u.deviceUI && s.page == u.page && s.serial == v.Serial && s.connection == v.Connection && len(s.hidden) > 0 {
			u.actionMenu = s
			s.menu.OptionList.Axis = layout.Vertical
			s.menu.OptionList.ScrollTo(0)
			u.beginPopup(&s.toggle)
			return true
		}
	}
	return false
}

func (u *Window) closeActionMenu() {
	if s := u.actionMenu; s != nil {
		u.modalReturnFocus = &s.toggle
	}
	u.actionMenu = nil
}

func (u *Window) updateActionMenu(gtx layout.Context) *widget.Clickable {
	s, v := u.actionMenu, u.current()
	if s.owner != u.deviceUI || s.page != u.page || s.serial != v.Serial || s.connection != v.Connection {
		u.closeActionMenu()
		return nil
	}
	if u.popup.outside.Clicked(gtx) {
		u.closeActionMenu()
		return nil
	}
	for u.popup.surface.Clicked(gtx) {
	}
	buttons := []*widget.Clickable{}
	rows := []int{}
	for i, a := range s.hidden {
		if a.enabled == nil || a.enabled() {
			buttons = append(buttons, a.button)
			rows = append(rows, i)
		} else if gtx.Source.Focused(a.button) {
			u.popup.focusPending = true
		}
	}
	u.popupKeys(gtx, buttons, nil, &s.menu.OptionList, rows)
	for _, a := range s.hidden {
		if a.button.Clicked(gtx) && (a.enabled == nil || a.enabled()) {
			u.closeActionMenu()
			return a.button
		}
	}
	return nil
}

func (u *Window) actionMenuPanel(gtx layout.Context) layout.Dimensions {
	s := u.actionMenu
	s.menu.Options = nil
	for _, a := range s.hidden {
		s.menu.Options = append(s.menu.Options, func(gtx layout.Context) layout.Dimensions {
			if a.enabled != nil && !a.enabled() {
				gtx = gtx.Disabled()
			}
			return component.MenuItem(u.theme, a.button, a.label).Layout(gtx)
		})
	}
	return component.Menu(u.theme, &s.menu).Layout(gtx)
}
