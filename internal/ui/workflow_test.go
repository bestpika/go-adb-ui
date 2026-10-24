package ui

import (
	"image"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func TestInstalledMinKBValidation(t *testing.T) {
	for _, tc := range []struct {
		text    string
		value   int64
		enabled bool
	}{
		{"", 0, false}, {" \t ", 0, false}, {"0", 0, true}, {" 1 ", 1024, true}, {"001024", 1 << 20, true},
		{strconv.FormatInt(math.MaxInt64/1024, 10), math.MaxInt64 / 1024 * 1024, true},
	} {
		value, enabled, err := parseInstalledMinKB(tc.text)
		if err != nil || value != tc.value || enabled != tc.enabled {
			t.Fatalf("%q: %d %t %v", tc.text, value, enabled, err)
		}
	}
	for _, text := range []string{"-1", "+1", "1.5", "1e3", "1 KB", "1,024", "１", "1 2", "1\n2", strconv.FormatInt(math.MaxInt64/1024+1, 10), "99999999999999999999999999"} {
		if _, enabled, err := parseInstalledMinKB(text); err == nil || !enabled {
			t.Fatalf("不應接受 %q", text)
		}
	}
}

func TestInstalledMemoryFiltersComposeWithoutMonitoring(t *testing.T) {
	for _, tc := range []struct {
		name, minKB, search     string
		memoryOnly, runningOnly bool
		category                int
		want                    []string
	}{
		{name: "default", want: []string{"above", "below", "exact", "partial", "unknown", "zero"}},
		{name: "positive_only", memoryOnly: true, want: []string{"above", "below", "exact", "partial"}},
		{name: "independent_inclusive_threshold", minKB: "2", want: []string{"above", "exact", "partial"}},
		{name: "raw_bytes_not_rounded", minKB: "3", want: []string{"above"}},
		{name: "zero_threshold", minKB: "0", want: []string{"above", "below", "exact", "partial", "zero"}},
		{name: "positive_and_zero_threshold", memoryOnly: true, minKB: "0", want: []string{"above", "below", "exact", "partial"}},
		{name: "intersection", memoryOnly: true, minKB: "2", runningOnly: true, category: 1, search: "exact", want: []string{"exact"}},
		{name: "system_filter", minKB: "2", category: 2, want: []string{"above"}},
		{name: "running_filter", minKB: "2", runningOnly: true, want: []string{"above", "exact"}},
		{name: "none", minKB: "999999"},
		{name: "invalid", minKB: "-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := layoutFixture()
			u.installedUnit.SetText("KB")
			s := &recordingActions{accept: true}
			u.Service = s
			v := u.current()
			v.Selected, v.InstalledAt = false, time.Now()
			v.Installed, v.AppRanking = nil, nil
			v.SystemPackages = map[string]bool{"org.example.above": true}
			for _, a := range []struct {
				name, status string
				pss          int64
			}{
				{"above", "valid", 3072}, {"below", "valid", 2047}, {"exact", "valid", 2048}, {"partial", "partial", 2048}, {"zero", "valid", 0}, {"unknown", "", 0},
			} {
				pkg := "org.example." + a.name
				v.Installed = append(v.Installed, device.Installed{Package: pkg})
				if a.status != "" {
					g := device.RankedApp{Key: pkg, Package: pkg, Status: a.status, PSS: a.pss}
					if a.status == "valid" {
						g.Processes = []device.AppProcess{{PID: 123}}
					}
					v.AppRanking = append(v.AppRanking, g)
				}
			}
			v.AppRanking = append(v.AppRanking, device.RankedApp{Key: "shared", Status: "shared_uid", PSS: 4096, Detail: "共用歸屬保持獨立"})
			u.memoryOnly.Value, u.runningOnly.Value = tc.memoryOnly, tc.runningOnly
			u.installedMinKB.SetText(tc.minKB)
			u.installedSearch.SetText(tc.search)
			u.installedFilter = tc.category
			entries := u.installedEntries(v)
			var got []string
			for _, entry := range entries {
				got = append(got, strings.TrimPrefix(entry.pkg, "org.example."))
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatal("篩選結果錯誤", got, tc.want)
			}
			if len(u.visibleNames) != 0 || len(s.commands) != 0 {
				t.Fatal("篩選不得啟動查詢或監測", s.commands)
			}
			if tc.name == "independent_inclusive_threshold" || tc.name == "invalid" {
				u.snapshot.Devices = []application.View{v}
				u.page = appsPage
				var r input.Router
				var ops op.Ops
				for range 2 {
					frameLayout(u, &r, &ops, image.Pt(1920, 1800), 1)
				}
				text := semanticText(r.AppendSemantics(nil))
				requiredText := []string{"僅有用量", "PSS 用量下限", "僅執行中", "查看未歸屬用量"}
				if tc.name == "invalid" {
					requiredText = append(requiredText, "用量門檻須為非負整數", "修正前暫不顯示個別 App")
					if strings.Contains(text, "沒有符合條件的 App") {
						t.Fatal("輸入錯誤不得冒充沒有符合的 App", text)
					}
				} else {
					requiredText = append(requiredText, "partial")
				}
				for _, required := range requiredText {
					if !strings.Contains(text, required) {
						t.Fatal("缺少篩選或品質標示", required, text)
					}
				}
				for _, c := range s.commands {
					if c.Kind == "monitor" || c.Kind == "refresh-ranking" || c.Kind == "refresh-installed" {
						t.Fatal("篩選不應啟動監測或刷新", c)
					}
				}
			}
		})
	}
}

func TestSharedEndpointChoosesOnlyExplicitPairOrConnectAndClearsOnSuccess(t *testing.T) {
	u := layoutFixture()
	u.page = 5
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1200, 780), 1) }
	u.endpoint.SetText("192.0.2.1:37000")
	u.pairing.SetText("123456")
	frame()
	if len(s.commands) != 0 || u.pairing.Mask != 0 {
		t.Fatal("輸入不應自動送出或遮罩")
	}
	u.connect.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "pair" || s.commands[0].Text != "192.0.2.1:37000 123456" || u.pairing.Text() != "123456" {
		t.Fatal(s.commands)
	}
	u.snapshot.PairSuccess++
	u.snapshot.PairRequestID = s.commands[0].RequestID
	frame()
	if u.pairing.Text() != "" || len(s.commands) != 1 {
		t.Fatal("成功應清碼但不自動連線")
	}
	u.endpoint.SetText("192.0.2.1:5555")
	u.connect.Click()
	frame()
	if len(s.commands) != 2 || s.commands[1].Kind != "connect" || s.commands[1].Text != "192.0.2.1:5555" {
		t.Fatal(s.commands)
	}
}

func TestOlderPairSuccessDoesNotClearNewerSubmittedCode(t *testing.T) {
	u := layoutFixture()
	u.page = 5
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1200, 780), 1) }
	u.endpoint.SetText("192.0.2.1:37000")
	u.pairing.SetText("123456")
	u.connect.Click()
	frame()
	u.pairing.SetText("654321")
	u.connect.Click()
	frame()
	u.snapshot.PairSuccess++
	u.snapshot.PairRequestID = s.commands[0].RequestID
	frame()
	if u.pairing.Text() != "654321" {
		t.Fatal("前次成功不可清除較新的送出內容")
	}
	u.snapshot.PairSuccess++
	u.snapshot.PairRequestID = s.commands[1].RequestID
	frame()
	if u.pairing.Text() != "" || len(s.commands) != 2 {
		t.Fatal("只有對應請求成功才清碼，且不自動連線")
	}
}

func TestIntegratedAppsShowMemoryAndMissingWithoutStartingMonitoring(t *testing.T) {
	u := layoutFixture()
	u.page = appsPage
	v := u.current()
	v.Selected = false
	v.AppRanking = []device.RankedApp{{Key: "app/org.example.game", Package: "org.example.game", Status: "partial", PSS: 25 << 20, Processes: []device.AppProcess{{PID: 123}}}}
	u.snapshot.Devices = []application.View{v}
	u.installedSearch.SetText("org.example.game")
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	frameLayout(u, &r, &ops, image.Pt(1920, 1080), 1)
	text := semanticText(r.AppendSemantics(nil))
	if !strings.Contains(text, "25.0 MiB") || !strings.Contains(text, "資料不完整") || strings.Contains(text, "partial") {
		t.Fatal(text)
	}
	for _, c := range s.commands {
		if c.Kind == "monitor" || c.Kind == "refresh-ranking" {
			t.Fatal("瀏覽不應監測", c)
		}
	}
	u.installedSearch.SetText("org.example.browser")
	frameLayout(u, &r, &ops, image.Pt(1920, 1080), 1)
	if text = semanticText(r.AppendSemantics(nil)); !strings.Contains(text, "用量未取得") || !strings.Contains(text, "—") {
		t.Fatal(text)
	}
	u.monitorCurrent.Click()
	frameLayout(u, &r, &ops, image.Pt(1920, 1080), 1)
	if s.commands[len(s.commands)-1].Kind != "monitor" {
		t.Fatal(s.commands)
	}
}

func TestRebuildConfirmationIsIsolatedAndSingleUse(t *testing.T) {
	u := layoutFixture()
	u.snapshot.DatabaseError = "no such table"
	u.snapshot.RebuildConfirmation = &application.RebuildConfirmation{Token: "proof", Expires: time.Now().Add(time.Minute)}
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1200, 780), 1) }
	frame()
	text := semanticText(r.AppendSemantics(nil))
	if !strings.Contains(text, "不保留備份") || !strings.Contains(text, "功能不因重建鎖定") || strings.Contains(text, "持續鎖定") {
		t.Fatal("重建說明應明確清空、不備份且不鎖功能", text)
	}
	u.connect.Click()
	frame()
	if len(s.commands) != 0 {
		t.Fatal("確認期間背景仍可操作")
	}
	u.confirmRebuild.Click()
	frame()
	u.confirmRebuild.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "confirm-rebuild" || s.commands[0].Text != "proof" {
		t.Fatal(s.commands)
	}
}

func TestSmallAppsPageShowsFirstMemoryWithoutScrolling(t *testing.T) {
	u := layoutFixture()
	u.page = appsPage
	var r input.Router
	var ops op.Ops
	frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25)
	nodes := r.AppendSemantics(nil)
	for label, bounds := range choiceLabels(nodes) {
		if label == "600.0 MiB" {
			var measure op.Ops
			gtx := layout.Context{Ops: &measure, Constraints: layout.Constraints{Max: image.Pt(bounds.Dx(), 600)}, Metric: unit.Metric{PxPerDp: 1.25, PxPerSp: 1.25}}
			// List 的語意範圍可能延伸至無限高，改以文字實際高度核對內文可視區。
			textBounds := image.Rectangle{Min: bounds.Min, Max: bounds.Min.Add(u.singleLine(label, 22)(gtx).Size)}
			if !textBounds.In(image.Rect(0, 0, 850, 600-gtx.Dp(12))) {
				t.Fatal("第一筆 App 用量不得被小視窗裁切", textBounds)
			}
			return
		}
	}
	t.Fatal("小視窗首屏應可讀到第一筆 App 用量", semanticText(nodes))
}
