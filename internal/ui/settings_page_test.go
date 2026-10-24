package ui

import (
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"image"
	"strings"
	"testing"
)

func TestAddDeviceAlwaysOpensConnectionCategoryWithoutLosingDrafts(t *testing.T) {
	u := layoutFixture()
	u.showSettings(settingsGitHub)
	s := &recordingActions{accept: true}
	u.Service = s
	u.adb.SetText("未保存工具路徑")
	u.githubRepo.SetText("owner/draft")
	u.githubPAT.SetText("fixture-secret")
	u.endpoint.SetText("192.0.2.1:5555")
	u.pairing.SetText("123456")
	u.addDevice.Click()
	var r input.Router
	var ops op.Ops
	frameLayout(u, &r, &ops, image.Pt(1484, 900), 1)
	if u.page != 5 || u.settingsCategory != settingsConnection || u.activeTab != "" {
		t.Fatal("新增裝置沒有進入連線分類")
	}
	if u.adb.Text() != "未保存工具路徑" || u.githubRepo.Text() != "owner/draft" || u.githubPAT.Text() != "fixture-secret" || u.endpoint.Text() != "192.0.2.1:5555" || u.pairing.Text() != "123456" || len(s.commands) != 0 {
		t.Fatal("新增裝置清掉草稿或自行派發操作")
	}
}

func TestUnifiedSettingsKeepDraftsAndOnlyGitHubCategoryContainsCredentialForm(t *testing.T) {
	u := layoutFixture()
	u.navigate(5)
	s := &recordingActions{accept: true}
	u.Service = s
	u.adb.SetText("未保存路徑")
	u.githubRepo.SetText("owner/draft")
	u.githubPAT.SetText("fixture-secret")
	u.endpoint.SetText("192.0.2.1:5555")
	u.pairing.SetText("123456")
	var r input.Router
	var ops op.Ops
	for category := range settingsCategories {
		u.nav[settingsPages[category]].Click()
		frameLayout(u, &r, &ops, image.Pt(1484, 900), 1)
		if u.page != settingsPages[category] || u.settingsCategory != category {
			t.Fatal("設定未進入獨立頁面")
		}
		text := connectionRowText(u, u.unifiedSettingsRows(u.current()))
		if strings.Contains(text, "新的 PAT，留空保留已保存憑證") != (category == settingsGitHub) {
			t.Fatalf("憑證表單出現於錯誤分類：%d", category)
		}
	}
	if u.adb.Text() != "未保存路徑" || u.githubRepo.Text() != "owner/draft" || u.githubPAT.Text() != "fixture-secret" || u.endpoint.Text() != "192.0.2.1:5555" || u.pairing.Text() != "123456" || len(s.commands) != 0 {
		t.Fatal("切換分類遺失草稿或派發操作")
	}
	u.navigate(6)
	if u.page != 6 || u.settingsCategory != settingsTools {
		t.Fatal("工具相容入口未導向分類")
	}
	u.navigate(7)
	if u.page != 7 || u.settingsCategory != settingsSampling {
		t.Fatal("採樣相容入口未導向分類")
	}
	u.page = catalogPage
	text := connectionRowText(u, u.catalogRows())
	if strings.Contains(text, "新的 PAT，留空保留已保存憑證") || strings.Contains(text, "JSON 相對檔案路徑") {
		t.Fatal("名稱頁仍重複設定表單")
	}
}

func TestHumanStatusAndEmptyDiagnosticsContainNoPlaceholderDebris(t *testing.T) {
	u := layoutFixture()
	u.snapshot.Features = application.FeatureSnapshot{}
	u.page = catalogPage
	text := connectionRowText(u, []layout.Widget{u.githubStatus()})
	if !strings.Contains(text, "PAT：未設定") || strings.Contains(text, "false") || strings.Contains(text, "·") || strings.Contains(text, "尚未確認") {
		t.Fatalf("空欄或布林外露：%s", text)
	}
	u.snapshot.Devices = nil
	u.selected = ""
	u.page = 8
	text = connectionRowText(u, u.diagnosticRows(application.View{}))
	for _, bad := range []string{"目前連線", "裝置狀態", "MemAvailable", "尚無有效資料", "false"} {
		if strings.Contains(text, bad) {
			t.Fatalf("沒有裝置仍印空診斷：%s", text)
		}
	}
	if statusParts("", "連線中", "", "完成") != "連線中 · 完成" {
		t.Fatal("非空狀態拼接錯誤")
	}
}

func TestGlobalAliasDialogSavesOnlyOnExplicitConfirmation(t *testing.T) {
	u := layoutFixture()
	u.navigate(catalogPage)
	s := &recordingActions{accept: true}
	u.Service = s
	u.openAliasDialog("org.example.app", false, &u.catalogAdd)
	u.catalogAlias.SetText("My alias")
	var r input.Router
	var ops op.Ops
	frameLayout(u, &r, &ops, image.Pt(1200, 900), 1)
	if u.catalogAlias.Text() != "My alias" || len(s.commands) != 0 {
		t.Fatal("開啟別名視窗自行保存或破壞草稿")
	}
	u.catalogSave.Click()
	frameLayout(u, &r, &ops, image.Pt(1200, 900), 1)
	u.catalogSave.Click()
	frameLayout(u, &r, &ops, image.Pt(1200, 900), 1)
	if len(s.commands) != 1 || s.commands[0].Kind != "catalog-alias" || s.commands[0].Locale != "" || s.commands[0].Text != "My alias" {
		t.Fatalf("明確保存未使用唯一別名：%v", s.commands)
	}
}

func TestGlobalAliasDialogEscapeKeepsValueAndRestoresKeyboardFocus(t *testing.T) {
	u := layoutFixture()
	u.navigate(catalogPage)
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1200, 900), 1) }
	frame()
	u.catalogAdd.Click()
	frame()
	frame()
	if !u.aliasDialog.open {
		t.Fatal("自訂名稱視窗未展開")
	}
	u.catalogAlias.SetText("未保存名稱")
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	frame()
	if u.aliasDialog.open || !r.Source().Focused(&u.catalogAdd) || len(s.commands) != 0 {
		t.Fatal("Esc 未取消草稿或未恢復焦點")
	}
}
