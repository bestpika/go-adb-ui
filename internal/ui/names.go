package ui

import (
	"time"

	"gioui.org/layout"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

// Only a laid-out row may request a local name; building off-screen rows is inert.
func (u *Window) visibleName(v application.View, pkg string, row layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if u.Service != nil && v.Selected && v.Identity.Session != "" && u.snapshot.Settings.AAPT2 != "" && u.snapshot.DatabaseError == "" && u.snapshot.Closing == nil {
			key := v.Identity.Session + "/" + pkg
			if u.visibleNames == nil {
				u.visibleNames = map[string]time.Time{}
			}
			now := time.Now()
			if at := u.visibleNames[key]; at.IsZero() || now.Sub(at) >= time.Minute {
				if u.Service.Send(application.Command{Kind: "name-visible", Serial: v.Serial, Package: pkg}) {
					if len(u.visibleNames) >= 128 {
						var oldest string
						for k, t := range u.visibleNames {
							if oldest == "" || t.Before(u.visibleNames[oldest]) {
								oldest = k
							}
						}
						delete(u.visibleNames, oldest)
					}
					u.visibleNames[key] = now
				}
			}
		}
		return row(gtx)
	}
}
