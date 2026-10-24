package ui

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// help 重用官方圖示及滑鼠／鍵盤提示，以固定識別保留焦點，不派發操作。
func (u *Window) help(id, description string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.helpButtons == nil {
			u.helpButtons = map[string]*widget.Clickable{}
		}
		b := u.helpButtons[id]
		if b == nil {
			b = &widget.Clickable{}
			u.helpButtons[id] = b
		}
		if u.helpRestorePending && b == u.helpReturn {
			if gtx.Source.Focused(b) {
				u.helpRestorePending = false
			} else {
				gtx.Execute(key.FocusCmd{Tag: b})
			}
		}
		for b.Clicked(gtx) {
			// 點擊只顯示說明，不觸發相鄰操作。
			if gtx.Enabled() {
				u.helpText, u.helpTitle, u.helpReturn = description, "說明", b
				u.helpFocusPending = true
				gtx.Execute(op.InvalidateCmd{})
				u.helpList.Position = layout.Position{}
				gtx.Execute(key.FocusCmd{Tag: &u.helpClose})
			}
		}
		return u.iconButton(b, iconInfo, "查看說明")(gtx)
	}
}

func (u *Window) closeHelp(gtx layout.Context) {
	u.helpText = ""
	gtx.Execute(op.InvalidateCmd{})
	u.helpRestorePending = true
	if u.helpReturn != nil {
		gtx.Execute(key.FocusCmd{Tag: u.helpReturn})
	}
}

func (u *Window) helpPanel(gtx layout.Context) layout.Dimensions {
	if u.helpFocusPending {
		if gtx.Source.Focused(&u.helpClose) {
			u.helpFocusPending = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &u.helpClose})
		}
	}
	return u.dialogFrame(gtx, u.heading(u.helpTitle), func(gtx layout.Context) layout.Dimensions {
		return material.List(u.theme, &u.helpList).Layout(gtx, 1, func(gtx layout.Context, _ int) layout.Dimensions { return u.text(u.helpText)(gtx) })
	}, u.iconAction(&u.helpClose, iconBack, "關閉", "關閉說明；Esc 亦可關閉", false, false))
}

func (u *Window) helpRow(id, summary, description string) layout.Widget {
	return u.helpLabel(u.note(summary), id, description)
}

func (u *Window) helpHeading(id, title, description string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		d := layout.Inset{Top: 12, Bottom: 4}.Layout(gtx,
			u.helpLabel(u.label(title, 18, u.theme.Palette.Fg), id, description))
		if u.helpText != "" && u.helpReturn == u.helpButtons[id] {
			u.helpTitle = title
		}
		return d
	}
}

func (u *Window) helpLabel(label layout.Widget, id, description string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.help(id, description)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4}.Layout(gtx, label)
			}))
	}
}
