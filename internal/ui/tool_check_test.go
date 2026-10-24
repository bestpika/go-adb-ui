package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

func TestToolDetectionUsesUnsavedDraftAndDoesNotGateDownloads(t *testing.T) {
	for _, kind := range []string{"adb"} {
		for _, status := range []string{"", "ready", "failed", "running"} {
			u := layoutFixture()
			fixtureRoute(u, 6)
			s := &recordingActions{accept: true}
			u.Service = s
			u.toolEditor(kind).SetText(`C:\尚未保存\tool.exe`)
			u.snapshot.ToolChecks = map[string]application.ToolCheck{kind: {Path: u.toolEditor(kind).Text(), Status: status, Detail: "fixture", At: time.Now()}}
			u.snapshot.ToolDownload = &application.ToolDownload{Kind: kind, Status: "failed"}
			if u.toolDownloadBusy() {
				t.Fatal("偵測結果或舊下載失敗阻擋下載", kind, status)
			}
			var router input.Router
			var ops op.Ops
			gtx := layout.Context{Ops: &ops, Source: router.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1000, 700))}
			b := &u.checkADB
			d := &u.downloadADB
			b.Click()
			d.Click()
			u.updateToolDownloads(gtx)
			if len(s.commands) != 2 || s.commands[0].Kind != "prepare-tool" || s.commands[0].Text != kind || s.commands[1].Kind != "check-tool" || s.commands[1].Text != u.toolEditor(kind).Text() || s.commands[1].Package != kind {
				t.Fatal(s.commands)
			}
			for _, busy := range []string{"running", "canceling"} {
				u.snapshot.ToolDownload.Status = busy
				if !u.toolDownloadBusy() {
					t.Fatal("下載未防重送")
				}
			}
		}
	}
}
