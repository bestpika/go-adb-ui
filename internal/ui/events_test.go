package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func TestEventDetailsScrollableAndBounded(t *testing.T) {
	u := Window{theme: material.NewTheme(), eventExpanded: 1, eventButtons: map[int64]*widget.Clickable{999: {}}}
	u.snapshot.EventPage = &store.EventPage{Filter: store.EventFilter{Device: "phone", From: time.Now().Add(-time.Hour), To: time.Now()}, Events: []store.Event{{ID: 1, User: 10, Detail: strings.Repeat("保留完整決策證據\n", 2000)}}, NextID: 1}
	rows := u.eventRows()
	if len(rows) < 12 || len(u.eventButtons) != 1 || u.eventButtons[1] == nil {
		t.Fatal("明細或按鈕上限")
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(600, 400))}
	var list widget.List
	list.Axis = layout.Vertical
	d := list.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions { return rows[i](gtx) })
	if d.Size.Y > 400 {
		t.Fatal("長原因無法捲動")
	}
	u.eventExpanded = 0
	if len(u.eventRows()) != len(rows)-1 {
		t.Fatal("收合不應遺失其他事件")
	}
}
