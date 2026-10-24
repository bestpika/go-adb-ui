package ui

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func TestNavigationGroupsKeepExistingRoutes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		device   bool
		headings []string
		pages    []int
	}{
		{"device", true, []string{"裝置與 App", "保護與自動化", "紀錄查詢"}, []int{0, 9, 10, playStorePage, 4, 3, 2, 11}},
		{"global", false, []string{"紀錄與資料", "設定與診斷"}, []int{11, 12, 5, 6, 7, appearancePage, githubPage, 8}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var headings []string
			var routes []int
			seen := map[int]bool{}
			for _, item := range navigationItems(tc.device) {
				if item.Heading != "" {
					headings = append(headings, item.Heading)
					continue
				}
				if item.Page < 0 || item.Page >= len(pages) || seen[item.Page] {
					t.Fatalf("無效或重複的頁面：%d", item.Page)
				}
				seen[item.Page] = true
				routes = append(routes, item.Page)
			}
			if !slices.Equal(headings, tc.headings) || !slices.Equal(routes, tc.pages) {
				t.Fatalf("分組或排序不符：%v / %v", headings, routes)
			}
		})
	}
}

func TestNavigationVisualOrderAndClicksPreserveDrafts(t *testing.T) {
	for _, device := range []bool{false, true} {
		for _, scale := range []float32{1, 1.5, 2} {
			u := layoutFixture()
			if device {
				fixtureRoute(u, appsPage)
			} else {
				fixtureRoute(u, homePage)
			}
			u.adb.SetText("尚未保存的 ADB 路徑")
			u.githubRepo.SetText("owner/draft")
			u.endpoint.SetText("192.0.2.1:5555")
			u.pairing.SetText("123456")
			selected, activeTab := u.selected, u.activeTab
			s := &recordingActions{accept: true}
			u.Service = s
			var ops op.Ops
			var r input.Router
			gtx := layout.Context{Ops: &ops, Source: r.Source(), Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}, Now: time.Now()}
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(212), gtx.Dp(900)))
			u.navigation(gtx)
			r.Frame(&ops)
			labels := choiceLabels(r.AppendSemantics(nil))
			lastY := -1
			for _, item := range navigationItems(device) {
				if item.Heading != "" {
					continue
				}
				rect, ok := labels[pages[item.Page]]
				if !ok || rect.Min.Y <= lastY {
					t.Fatalf("裝置=%v 縮放=%v 選單順序錯誤：%q %v", device, scale, pages[item.Page], rect)
				}
				lastY = rect.Min.Y
				u.nav[item.Page].Click()
				gtx.Source = r.Source()
				u.update(gtx)
				if u.page != item.Page || u.selected != selected || u.activeTab != activeTab {
					t.Fatalf("排序改變路由或裝置範圍：%d / %d", u.page, item.Page)
				}
			}
			storeReads := 0
			for _, c := range s.commands {
				if c.Kind == "store-status" && device && c.Serial == selected {
					storeReads++
					continue
				}
				if c.Kind != "trace-history" || c.Serial != "" {
					t.Fatal("導覽不可派發手機變更或其他裝置工作", c)
				}
			}
			if device && storeReads != 1 || !device && storeReads != 0 {
				t.Fatal("只有進入商店頁可唯讀偵測一次", storeReads)
			}
			if u.adb.Text() != "尚未保存的 ADB 路徑" || u.githubRepo.Text() != "owner/draft" || u.endpoint.Text() != "192.0.2.1:5555" || u.pairing.Text() != "123456" {
				t.Fatalf("選單切換遺失草稿或派發工作：%v", s.commands)
			}
		}
	}
}
