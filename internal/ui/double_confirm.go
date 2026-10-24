package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

const confirmInterval = 500 * time.Millisecond

// 每個對話框只接受同一固定目標、期限內的兩次完整點擊。
type doubleConfirm struct {
	key   string
	first time.Time
}

func (d *doubleConfirm) reset() { *d = doubleConfirm{} }

func (d *doubleConfirm) observe(id string) {
	if d.key != "" && d.key != id {
		d.reset()
	}
}

func (d *doubleConfirm) label(gtx layout.Context) string {
	if !d.first.IsZero() && !gtx.Now.Before(d.first) && gtx.Now.Sub(d.first) <= confirmInterval {
		gtx.Execute(op.InvalidateCmd{At: d.first.Add(confirmInterval + time.Millisecond)})
		return "請再點一下確定"
	}
	return "雙擊確定"
}

func (d *doubleConfirm) accept(now time.Time, id string) bool {
	if id == "" {
		d.reset()
		return false
	}
	if d.key == id && !d.first.IsZero() && !now.Before(d.first) && now.Sub(d.first) <= confirmInterval {
		d.reset()
		return true
	}
	d.key, d.first = id, now
	return false
}
