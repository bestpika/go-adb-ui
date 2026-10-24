package ui

import (
	"gioui.org/layout"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

// Name lookup is scheduled from live PSS data, never from rendering or scrolling.
func (u *Window) visibleName(v application.View, pkg string, content ...layout.Widget) layout.Widget {
	if len(content) > 0 {
		return content[0]
	}
	return u.text(u.nameChoice(v, pkg).Text)
}
