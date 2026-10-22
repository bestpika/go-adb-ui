package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/config"
)

func TestSmallWindowScrollableConfirmations(t *testing.T) {
	for page := range pages {
		u := Window{theme: material.NewTheme(), page: page}
		u.list.Axis, u.sideList.Axis = layout.Vertical, layout.Vertical
		u.snapshot.Settings = config.Default()
		u.snapshot.StopConfirmation = &application.StopConfirmation{Name: strings.Repeat("很長的遊戲名稱", 20), Package: "org.example.game", Foreground: true, Protected: true, Expires: time.Now()}
		u.snapshot.StoreConfirmation = &application.StoreConfirmation{Game: "org.example.game"}
		u.snapshot.WirelessConfirmation = &application.WirelessConfirmation{}
		var ops op.Ops
		gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(850, 600)), Metric: unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25}, Now: time.Now()}
		d := u.layout(gtx)
		if d.Size.X > 850 || d.Size.Y > 600 {
			t.Fatalf("page %d overflow %v", page, d.Size)
		}
		if len(u.rows()) < 10 {
			t.Fatal("confirmation rows missing")
		}
	}
}
