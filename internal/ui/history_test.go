package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func TestComparisonChartGapsAndScope(t *testing.T) {
	a := store.Bucket{Index: 1, Count: 1, Session: "one", Max: 100}
	b := a
	b.Index = 2
	if !connected(a, b) {
		t.Fatal("adjacent")
	}
	for _, change := range []func(*store.Bucket){func(v *store.Bucket) { v.Break = true }, func(v *store.Bucket) { v.Session = "two" }, func(v *store.Bucket) { v.Index = 3 }, func(v *store.Bucket) { v.Count = 0 }} {
		c := b
		change(&c)
		if connected(a, c) {
			t.Fatal("connected across gap")
		}
	}
	p := &store.Comparison{Device: "one", User: 0, Width: 600, From: time.Now().Add(-time.Hour), To: time.Now(), Series: []store.Series{{Package: "org.example.one", Buckets: []store.Bucket{a, b}}}}
	u := Window{theme: material.NewTheme(), deviceUI: newDeviceUI("")}
	u.snapshot.HistoryPlot = p
	if comparisonMax(p) != 100 {
		t.Fatal("lost peak")
	}
	if len(u.historyRows(application.View{Identity: device.Identity{ID: "two"}})) != 1 {
		t.Fatal("other scope displayed")
	}
	if len(u.historyRows(application.View{Identity: device.Identity{ID: "one"}})) != 4 {
		t.Fatal("legend missing")
	}
	var ops op.Ops
	d := u.comparisonChart(p)(layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(500, 300))})
	if d.Size.X != 500 {
		t.Fatal(d)
	}
}

func TestMarkerPositionsAndDisclosure(t *testing.T) {
	start := time.Unix(100000, 0)
	p := &store.Comparison{From: start, To: start.Add(time.Hour)}
	for _, v := range []struct {
		d  time.Duration
		x  int
		ok bool
	}{{0, 2, true}, {30 * time.Minute, 250, true}, {time.Hour, 498, true}, {-time.Second, 0, false}, {time.Hour + time.Second, 0, false}} {
		x, ok := markerX(p, store.ChartMarker{At: start.Add(v.d)}, 500)
		if x != v.x || ok != v.ok {
			t.Fatal(v, x, ok)
		}
	}
	u := Window{theme: material.NewTheme(), deviceUI: newDeviceUI("")}
	p.Markers = []store.ChartMarker{{ID: "one", Source: "stop", At: start, Detail: "完整原因"}}
	if len(u.markerRows(p)) != 2 {
		t.Fatal("事件詳情不應占用背景資料列")
	}
	u.snapshot.HistoryPlot = p
	u.historyMarkerButtons["one"].Click()
	var ops op.Ops
	u.updateSubfunctionTriggers(layout.Context{Ops: &ops})
	if u.subfunction == nil || u.subfunction.details[1] != "完整原因" {
		t.Fatal("完整事件未移至彈窗")
	}
	u.closeSubfunction()
	p.Markers = nil
	u.markerRows(p)
	if len(u.historyMarkerButtons) != 0 {
		t.Fatal("按鈕未清除")
	}
	p.MarkerError = "超量"
	if len(u.markerRows(p)) != 1 {
		t.Fatal("錯誤提示")
	}
}
