package ui

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/x/component"
	"image"
)

type memoryUnitSelect struct {
	value          string
	open           bool
	toggle, kb, mb widget.Clickable
	menu           component.MenuState
}

func (s *memoryUnitSelect) Text() string {
	if s.value == "KB" {
		return "KB"
	}
	return "MB"
}
func (s *memoryUnitSelect) SetText(value string) bool {
	if value != "KB" && value != "MB" {
		return false
	}
	s.value = value
	return true
}
func (s *memoryUnitSelect) update(gtx layout.Context) {
	if s.toggle.Clicked(gtx) {
		s.open = !s.open
	}
	for _, option := range []struct {
		b     *widget.Clickable
		value string
	}{{&s.kb, "KB"}, {&s.mb, "MB"}} {
		if option.b.Clicked(gtx) {
			s.value, s.open = option.value, false
			gtx.Execute(key.FocusCmd{Tag: &s.toggle})
		}
	}
}
func (u *Window) memoryUnitField(gtx layout.Context) layout.Dimensions {
	s := &u.installedUnit
	return u.toolbarItem("單位", 72, func(gtx layout.Context) layout.Dimensions {
		d := u.button(&s.toggle, s.Text()+" ▾")(gtx)
		u.recordPopupAnchor(&s.toggle, image.Rectangle{Max: d.Size})
		return d
	})(gtx)
}

func (u *Window) unitMenuPanel(gtx layout.Context) layout.Dimensions {
	s := &u.installedUnit
	s.menu.OptionList.Axis = layout.Vertical
	s.menu.Options = []func(layout.Context) layout.Dimensions{component.MenuItem(u.theme, &s.kb, "KB").Layout, component.MenuItem(u.theme, &s.mb, "MB").Layout}
	return component.Menu(u.theme, &s.menu).Layout(gtx)
}
