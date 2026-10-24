package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"github.com/bestpika/go-adb-ui/internal/adb"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

func TestSettingsPagesAndDraftsWithoutDevice(t *testing.T) {
	u := layoutFixture()
	u.snapshot.Devices = nil
	u.selected = ""
	u.adb.SetText("ADB 草稿")
	u.importLocalPath.SetText("HTML 草稿")
	u.toolsRoot.SetText("工具草稿")
	var r input.Router
	var ops op.Ops
	for _, page := range []int{5, 6, 7, appearancePage, githubPage, 8} {
		u.navigate(page)
		frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25)
		text := semanticText(r.AppendSemantics(nil))
		if !strings.Contains(text, pages[u.page]) || strings.Contains(text, "請由上方選取裝置") {
			t.Fatal(page, text)
		}
		if page == 6 && (u.page != 6 || u.settingsCategory != settingsTools) {
			t.Fatal("工具未進獨立頁面")
		}
		if page == 7 && (u.page != 7 || u.settingsCategory != settingsSampling) {
			t.Fatal("採樣與安全未進獨立頁面")
		}
	}
	if len(pages) != 16 {
		t.Fatalf("頁面數量錯誤：%d", len(pages))
	}
	if u.adb.Text() != "ADB 草稿" || u.importLocalPath.Text() != "HTML 草稿" || u.toolsRoot.Text() != "工具草稿" {
		t.Fatal("換頁修改草稿")
	}
}

func TestHelpModalSafetyAndDismissal(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	u.page = 6
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1200, 780), 1) }
	frame()
	b := u.helpButtons["tool-directory"]
	if b == nil {
		t.Fatal("缺說明")
	}
	b.Click()
	frame()
	frame()
	if u.helpText == "" || !r.Source().Focused(&u.helpClose) {
		t.Fatalf("未開中央說明或未聚焦關閉 text=%q focus=%v", u.helpText, r.Source().Focused(&u.helpClose))
	}
	r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(600, 350)}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(600, 350)})
	frame()
	frame()
	if u.helpText == "" {
		t.Fatal("說明內容點擊穿透")
	}
	u.emergency.Click()
	frame()
	if u.page != 6 || len(s.commands) != 0 || s.emergency != 1 {
		t.Fatal("說明未隔離背景或擋住急停", s)
	}
	r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(5, 400)}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(5, 400)})
	frame()
	frame()
	if u.helpText != "" || len(s.commands) != 0 {
		t.Fatal("外部點擊未關閉或穿透")
	}
	// 清除直接注入但未在背景繪製的測試點擊，避免將其誤作真指標事件。
	u = layoutFixture()
	u.Service = s
	u.page = 6
	r = input.Router{}
	ops.Reset()
	frame()
	b = u.helpButtons["tool-directory"]
	b.Click()
	frame()
	frame()
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	frame()
	if u.helpText != "" {
		t.Fatal("Esc 未關閉")
	}
}

func TestDiscoveryConnectsSelectedServiceWithoutChangingDraftOrPairing(t *testing.T) {
	u := layoutFixture()
	u.page = 5
	s := &recordingActions{accept: true}
	u.Service = s
	u.snapshot.Discovery.Services = []adb.Service{{Name: "phone", Kind: "pair", Endpoint: "192.168.1.2:37000"}, {Name: "phone", Kind: "connect", Endpoint: "192.168.1.2:5555"}}
	u.snapshot.Discovery.ID = "discovery-one"
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1200, 780), 1) }
	frame()
	// 結果位於可捲動區，直接建構列建立穩定識別，不連接任何裝置。
	u.discoveryRows()
	u.discoveryButtons["phone/pair/192.168.1.2:37000"].Click()
	frame()
	if u.pairing.Text() != "" || u.endpoint.Text() != "192.168.1.2:37000" {
		t.Fatal("配對端點混用")
	}
	u.pairing.SetText("123456")
	u.discoveryButtons["phone/connect/192.168.1.2:5555"].Click()
	frame()
	if u.endpoint.Text() != "192.168.1.2:37000" || u.pairing.Text() != "123456" || len(s.commands) != 1 || s.commands[0].Kind != "connect-service" || s.commands[0].Text != "192.168.1.2:5555" || s.commands[0].RequestID != "discovery-one" || s.commands[0].Package != "phone" {
		t.Fatal("未固定候選或誤用配對草稿", s.commands)
	}
}

func TestEmbeddedIansuiAndFallbackRendering(t *testing.T) {
	theme := newTheme()
	if len(iansui) < 1<<20 || len(iansuiFaces) != 1 || theme.Face != iansuiFaces[0].Font.Typeface {
		t.Fatal("未內嵌單一字重")
	}
	u := layoutFixture()
	u.localMessage = "繁體中文 芫荽 臺客語 ㄅㄆㄇ Tâi-gí 123 • 𠮷 𪚥 😀"
	var r input.Router
	var ops op.Ops
	frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25)
	// 缺字交由 Gio 系統後備；實際字形與 Windows 輔助工具仍需人工驗收。
	if !strings.Contains(semanticText(r.AppendSemantics(nil)), "芫荽") {
		t.Fatal("中文未保留")
	}
}

func TestIndependentStorePageWithoutMonitoringPinsCommandsAndFiltersRecovery(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, playStorePage)
	s := &recordingActions{accept: true}
	u.Service = s
	v := u.current()
	v.Selected = false
	v.Store = &playstore.State{Device: v.Identity.ID, Session: v.Identity.Session, User: v.Identity.User, Install: "fixture", Enabled: 3, Installed: true, ForegroundKnown: true, DefaultSupported: true}
	v.StoreAt = time.Now()
	u.snapshot.Devices[0] = v
	u.snapshot.Games = nil
	u.snapshot.Pending = []playstore.Operation{
		{ID: "current", Device: v.Identity.ID, User: v.Identity.User, Install: "fixture", Origin: "independent", Status: "disabled"},
		{ID: "other", Device: "other-device", User: v.Identity.User, Origin: "independent", Status: "disabled"},
	}
	u.storeRows(v)
	if u.restoreButtons["current"] != nil || u.restoreButtons["other"] != nil || u.exportButtons["current"] == nil || u.exportButtons["other"] != nil {
		t.Fatal("商店頁重複啟用入口或混入其他裝置的操作")
	}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1200, 1100), 1) }
	frame()
	text := semanticText(r.AppendSemantics(nil))
	for _, want := range []string{"手動控制 Google Play 商店", "手動停用後僅手動啟用", "最後核對", "啟用商店", "重新偵測"} {
		if !strings.Contains(text, want) {
			t.Fatal("缺少獨立控制說明", want, text)
		}
	}
	if strings.Contains(text, "不必開始 RAM 監測或遊戲") {
		t.Fatal("一般說明仍常駐")
	}
	u.helpButtons["independent-store"].Click()
	frame()
	frame()
	if !strings.Contains(u.helpText, "不必開始 RAM 監測或遊戲") {
		t.Fatal("未以圈 i 開啟完整說明")
	}
	u.helpClose.Click()
	frame()
	frame()
	s.commands = nil
	u.independentStore.Click()
	frame()
	u.refreshStore.Click()
	frame()
	if len(s.commands) != 2 || s.commands[0].Kind != "prepare-store-enable" || s.commands[1].Kind != "store-status" {
		t.Fatal(s.commands)
	}
	for _, c := range s.commands {
		if c.Serial != v.Serial {
			t.Fatal("商店操作未固定目前裝置", c)
		}
	}
	u.snapshot.StoreConfirmation = &application.StoreConfirmation{Independent: true, Serial: v.Serial, Token: "independent", Expires: time.Now().Add(time.Minute)}
	frame()
	frame()
	text = semanticText(r.AppendSemantics(nil))
	if !strings.Contains(text, "手動商店控制，不綁定遊戲") || !strings.Contains(text, "正常關閉標籤或程式都不會啟用") || strings.Contains(text, "手動或正常關閉此裝置標籤") || strings.Contains(text, "本次遊戲暫停商店") {
		t.Fatal("獨立確認沿用遊戲授權說明", text)
	}
}

func TestStoreEntryDetectsOnceAndRejectsUnknownActions(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, playStorePage)
	s := &recordingActions{accept: true}
	u.Service = s
	u.updateStoreEntry()
	u.updateStoreEntry()
	if len(s.commands) != 1 || s.commands[0].Kind != "store-status" {
		t.Fatal(s.commands)
	}
	v := u.current()
	v.Connection += "-reconnected"
	u.snapshot.Devices[0] = v
	u.updateStoreEntry()
	u.updateStoreEntry()
	if len(s.commands) != 2 {
		t.Fatal("新連線應只偵測一次", s.commands)
	}
	u.navigate(0)
	u.updateStoreEntry()
	u.navigate(playStorePage)
	u.updateStoreEntry()
	if len(s.commands) != 3 {
		t.Fatal("重進商店頁未偵測", s.commands)
	}
	if storeActionReason(v) == "" {
		t.Fatal("未知狀態不得操作")
	}
	v.Store = &playstore.State{Device: v.Identity.ID, Session: v.Identity.Session, User: v.Identity.User, Install: "fixture", Enabled: 3, Installed: true, ForegroundKnown: true, DefaultSupported: true}
	if reason := storeActionReason(v); reason != "" {
		t.Fatal(reason)
	}
	v.StoreLoading = true
	if storeActionReason(v) == "" {
		t.Fatal("偵測中不得操作")
	}
	v.StoreLoading, v.StoreError = false, "failure"
	if storeActionReason(v) == "" {
		t.Fatal("失敗不得沿用舊值")
	}
	v.StoreError, v.Store.Device = "", "other-device"
	if storeActionReason(v) == "" {
		t.Fatal("身分不符不得操作")
	}
}

func TestStoreInstallationChangeUsesSeparateReadOnlyConfirmation(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, playStorePage)
	s := &recordingActions{accept: true}
	u.Service = s
	v := u.current()
	v.Store = &playstore.State{Device: v.Identity.ID, Session: v.Identity.Session, User: v.Identity.User, Install: "new-install", Enabled: 3, Installed: true, ForegroundKnown: true, DefaultSupported: true}
	u.snapshot.Devices[0] = v
	u.snapshot.Pending = []playstore.Operation{{ID: "old", Device: v.Identity.ID, User: v.Identity.User, Install: "old-install", Origin: "independent", Status: "disabled"}}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1400), 1) }
	frame()
	frame()
	text := semanticText(r.AppendSemantics(nil))
	for _, want := range []string{"核對安裝變更", "缺少舊版", "不改手機"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
	s.commands = nil
	u.independentStore.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "prepare-store-enable" {
		t.Fatal(s.commands)
	}
	u.snapshot.StoreConfirmation = &application.StoreConfirmation{ResolveInstall: true, Independent: true, Operation: "old", InstallChange: "舊版缺少詳細安裝資訊", Token: "resolve", Serial: v.Serial, Expires: time.Now().Add(time.Minute)}
	frame()
	frame()
	text = semanticText(r.AppendSemantics(nil))
	for _, want := range []string{"兩次唯讀核對", "不啟用、不停用、不還原", "重新確認啟停", "舊版缺少詳細安裝資訊"} {
		if !strings.Contains(text, want) {
			t.Fatal(want, text)
		}
	}
	if !r.Source().Focused(&u.cancelStore) {
		t.Fatal("安裝變更確認仍須預設取消")
	}
	s.commands = nil
	u.confirmStore.Click()
	frame()
	if len(s.commands) != 0 {
		t.Fatal("首擊不可結案", s.commands)
	}
	u.confirmStore.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "confirm-store" || s.commands[0].Text != "resolve" {
		t.Fatal(s.commands)
	}
}

func TestIndependentStoreExternalEnableConfirmationSeparatesCheckAndDisable(t *testing.T) {
	for _, checkOnly := range []bool{false, true} {
		t.Run(map[bool]string{false: "重新停用需新風險同意", true: "僅唯讀核對結案"}[checkOnly], func(t *testing.T) {
			u := layoutFixture()
			fixtureRoute(u, playStorePage)
			s := &recordingActions{accept: true}
			u.Service = s
			v := u.current()
			c := &application.StoreConfirmation{Independent: true, Serial: v.Serial, Token: "external-enable", Original: 1, Expires: time.Now().Add(time.Minute)}
			if checkOnly {
				c.Operation, c.CheckEnabled, c.ObservedEnabled = "old-operation", true, 1
			} else {
				c.PreviousOperation = "old-operation"
			}
			u.snapshot.StoreConfirmation = c
			var r input.Router
			var ops op.Ops
			frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1) }
			frame()
			frame()
			text := semanticText(r.AppendSemantics(nil))
			want := "先以兩次唯讀核對結束舊停用紀錄"
			if checkOnly {
				want = "不送出啟用、停用或還原指令"
			}
			if !strings.Contains(text, want) || !strings.Contains(text, "com.android.vending") {
				t.Fatal("缺少固定目標或操作界線", text)
			}
			if !r.Source().Focused(&u.cancelStore) {
				t.Fatal("新確認未預設聚焦取消")
			}
			u.confirmStore.Click()
			frame()
			if len(s.commands) != 0 {
				t.Fatal("第一次確定不得成為新的操作授權", s.commands)
			}
			u.confirmStore.Click()
			frame()
			if len(s.commands) != 1 || s.commands[0].Kind != "confirm-store" || s.commands[0].Text != c.Token || !s.commands[0].Confirmed {
				t.Fatal("未以當次固定 token 確認", s.commands)
			}
		})
	}
}
