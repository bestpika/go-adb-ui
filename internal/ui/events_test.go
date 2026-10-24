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
	u := Window{theme: material.NewTheme(), deviceUI: newDeviceUI("")}
	u.eventButtons = map[int64]*widget.Clickable{999: {}}
	u.snapshot.EventPage = &store.EventPage{Filter: store.EventFilter{Device: "phone", From: time.Now().Add(-time.Hour), To: time.Now()}, Events: []store.Event{{ID: 1, User: 10, Detail: strings.Repeat("保留完整決策證據\n", 2000)}}, NextID: 1}
	rows := u.eventRows()
	if len(u.eventButtons) != 1 || u.eventButtons[1] == nil {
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
	u.eventButtons[1].Click()
	u.updateSubfunctionTriggers(gtx)
	if u.subfunction == nil || !strings.Contains(strings.Join(u.subfunction.details, ""), "保留完整決策證據") {
		t.Fatal("未在彈窗保留完整原因")
	}
	if len(u.eventRows()) != len(rows) {
		t.Fatal("開啟詳情不應改變背景資料列")
	}
	if d := u.subfunctionPanel(gtx); d.Size.Y > 400 {
		t.Fatal("詳情彈窗未限制捲動高度")
	}
	u.closeSubfunction()
	if len(u.eventRows()) != len(rows) {
		t.Fatal("關閉詳情不應遺失其他事件")
	}
}
