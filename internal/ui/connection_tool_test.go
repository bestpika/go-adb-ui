package ui

import (
	"image"
	"strings"
	"testing"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

func connectionRowText(u *Window, rows []layout.Widget) string {
	var r input.Router
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(1484, 16000))}
	u.stack(rows...)(gtx)
	r.Frame(&ops)
	return semanticText(r.AppendSemantics(nil))
}

func TestToolsAreCentralizedAndConnectionOnlyOffersJumpOnFailure(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, 6)
	text := connectionRowText(u, u.settingsRows(u.current()))
	for _, s := range []string{"ADB 路徑", "離線 HTML 匯入", "下載官方 ADB", "偵測工具狀態"} {
		if !strings.Contains(text, s) {
			t.Fatal("工具頁缺少管理入口", s, text)
		}
	}
	for _, status := range []string{"pending", "running", "ready", "failed", "skipped", "canceled"} {
		u.page = 5
		u.snapshot.ActiveADB = application.ToolCheck{Status: status, Detail: "生效工具結果", Version: "fixture version"}
		text = connectionRowText(u, u.connectionRows())
		for _, s := range []string{"ADB 路徑", "下載官方 ADB", "驗證並保存 ADB", "偵測工具狀態"} {
			if strings.Contains(text, s) {
				t.Fatal("連線頁重複管理工具", s, text)
			}
		}
		if strings.Contains(text, "前往工具設定") != (status == "failed") {
			t.Fatal("跳轉入口時機錯誤", status, text)
		}
		u.page = homePage
		u.snapshot.Devices = nil
		text = connectionRowText(u, u.homeRows())
		if strings.Contains(text, "下載官方 ADB") || strings.Contains(text, "ADB 路徑") {
			t.Fatal("首頁重複工具管理", text)
		}
		if strings.Contains(text, "前往工具設定") != (status == "failed") {
			t.Fatal("首頁跳轉時機錯誤", status, text)
		}
	}
}

func TestActiveADBEntryDoesNotRepeatOrUseDraftAndJumpPreservesWork(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, 5)
	s := &recordingActions{accept: true}
	u.Service = s
	u.snapshot.ActiveADBKey = "client-one"
	u.snapshot.ActiveADB = application.ToolCheck{Status: "running", Path: "active.exe"}
	u.adb.SetText("尚未保存的 ADB 草稿")
	u.importLocalPath.SetText("HTML 草稿")
	u.endpoint.SetText("192.0.2.1:5555")
	u.pairing.SetText("123456")
	u.snapshot.ToolDownload = &application.ToolDownload{ID: "download", Kind: "adb", Status: "running"}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(image.Pt(1484, 900))}
	for range 20 {
		u.updateActiveADB(gtx)
	}
	if len(s.commands) != 1 || s.commands[0].Kind != "check-active-adb" || s.commands[0].RequestID != "client-one" || s.commands[0].Text != "" {
		t.Fatal(s.commands)
	}
	u.adb.SetText("修改過的 ADB 草稿")
	u.snapshot.ToolChecks = map[string]application.ToolCheck{"adb": {Status: "ready", Path: u.adb.Text()}}
	u.updateActiveADB(gtx)
	if len(s.commands) != 1 {
		t.Fatal("草稿影響生效工具偵測", s.commands)
	}
	u.navigate(8)
	u.updateActiveADB(gtx)
	u.navigate(5)
	u.updateActiveADB(gtx)
	if len(s.commands) != 2 {
		t.Fatal("再次進入沒有重新偵測", s.commands)
	}
	u.snapshot.ActiveADBKey = "client-two"
	u.updateActiveADB(gtx)
	if len(s.commands) != 3 || s.commands[2].RequestID != "client-two" {
		t.Fatal("換工具沒有重查", s.commands)
	}
	u.snapshot.ActiveADB.Status = "ready"
	u.configureTools.Click()
	u.updateActiveADB(gtx)
	if u.page != 5 {
		t.Fatal("成功時顯示或執行跳轉")
	}
	u.snapshot.ActiveADB.Status = "failed"
	u.updateActiveADB(gtx)
	if u.page != 5 {
		t.Fatal("失敗自動跳頁")
	}
	u.configureTools.Click()
	u.updateActiveADB(gtx)
	if u.page != 6 || u.settingsCategory != settingsTools || u.adb.Text() != "修改過的 ADB 草稿" || u.importLocalPath.Text() != "HTML 草稿" || u.endpoint.Text() != "192.0.2.1:5555" || u.pairing.Text() != "123456" || u.snapshot.ToolDownload.Status != "running" || len(s.commands) != 3 {
		t.Fatal("跳轉遺失草稿或派發副作用", s.commands)
	}
	u.toolDownloadCancel.Click()
	u.updateToolDownloads(gtx)
	if len(s.commands) != 4 || s.commands[3].Kind != "cancel-tool-download" {
		t.Fatal("回工具頁不能取消下載", s.commands)
	}
}

func TestEmptyHomeActivelyChecksButDeviceHomeDoesNot(t *testing.T) {
	u := layoutFixture()
	u.page = homePage
	u.snapshot.Devices = nil
	u.snapshot.ActiveADBKey = "one"
	s := &recordingActions{accept: true}
	u.Service = s
	var ops op.Ops
	gtx := layout.Context{Ops: &ops}
	u.updateActiveADB(gtx)
	u.updateActiveADB(gtx)
	if len(s.commands) != 1 {
		t.Fatal(s.commands)
	}
	u.snapshot.Devices = layoutFixture().snapshot.Devices
	u.snapshot.ActiveADBKey = "two"
	u.updateActiveADB(gtx)
	if len(s.commands) != 1 {
		t.Fatal("裝置首頁不必要的工具偵測", s.commands)
	}
	u.snapshot.Devices = nil
	u.updateActiveADB(gtx)
	if len(s.commands) != 2 || s.commands[1].RequestID != "two" {
		t.Fatal(s.commands)
	}
}

func TestSettingsListUsesFullViewportButReadingAndEditorsAreBounded(t *testing.T) {
	for _, page := range []int{5, 6, 7, 8} {
		for _, scale := range []float32{1, 1.25, 2} {
			for _, width := range []int{680, 1484} {
				u := layoutFixture()
				fixtureRoute(u, page)
				var ops op.Ops
				gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Constraints: layout.Exact(image.Pt(width, 800))}
				maxRow := 0
				row := func(gtx layout.Context) layout.Dimensions {
					maxRow = max(maxRow, gtx.Constraints.Max.X)
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 80)}
				}
				rows := make([]layout.Widget, 40)
				for i := range rows {
					rows[i] = row
				}
				d := u.content(gtx, rows)
				if d.Size.X != width || maxRow < width-gtx.Dp(100) {
					t.Fatal("清單或捲軸未使用完整內容寬度", page, scale, width, d, maxRow)
				}
				gtx.Constraints = layout.Exact(image.Pt(width, 800))
				limit := min(width, gtx.Dp(920))
				if d := u.text(strings.Repeat("長說明", 200))(gtx); d.Size.X > limit {
					t.Fatal("文字未限制閱讀寬度", d, limit)
				}
				if d := u.editor(&u.adb, "ADB 路徑", "fixture")(gtx); d.Size.X > limit {
					t.Fatal("輸入欄位未限制寬度", d, limit)
				}
			}
		}
	}
}
