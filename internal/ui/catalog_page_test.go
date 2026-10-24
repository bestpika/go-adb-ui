package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/catalog"
)

func TestCatalogTableOnlyListsGlobalAliasesOnceAndSearchesOriginals(t *testing.T) {
	u := layoutFixture()
	u.navigate(catalogPage)
	u.snapshot.Features.Catalog = catalog.Document{Format: 2, Aliases: map[string]string{"org.example.a": "共用名稱", "org.example.clear": ""}, Entries: []catalog.Entry{{ID: "org.example.a", Locale: "zh-TW", Name: "原名"}, {ID: "org.example.a", Locale: "en", Name: "Original"}, {ID: "org.example.other", Locale: "zh-TW", Name: "不列出"}}}
	rows := u.catalogEntries()
	if len(rows) != 1 || rows[0].id != "org.example.a" || !strings.Contains(rows[0].original, "Original") || !strings.Contains(rows[0].original, "原名") {
		t.Fatal(rows)
	}
	u.catalogSearch.SetText("original")
	if len(u.catalogEntries()) != 1 {
		t.Fatal("不能搜尋原名")
	}
	u.catalogSearch.SetText("不列出")
	if len(u.catalogEntries()) != 0 {
		t.Fatal("未設定自訂名稱也列出")
	}
	u.catalogSearch.SetText("")
	var r input.Router
	var ops op.Ops
	frameLayout(u, &r, &ops, image.Pt(1920, 1080), 1)
	text := semanticText(r.AppendSemantics(nil))
	for _, label := range []string{"App ID", "原名", "自訂名稱", "操作", "共用名稱"} {
		if !strings.Contains(text, label) {
			t.Fatalf("表格缺欄位 %s：%s", label, text)
		}
	}
}

func TestAliasDialogFooterVisibleAndBackgroundTableScrollPreserved(t *testing.T) {
	for _, size := range []image.Point{image.Pt(680, 480), image.Pt(850, 600), image.Pt(1920, 1080)} {
		for _, scale := range []float32{1, 1.25, 2} {
			u := layoutFixture()
			u.navigate(catalogPage)
			u.snapshot.Features.Catalog = catalog.Document{Format: 2, Aliases: map[string]string{"org.example.app": "唯一名稱"}}
			var r input.Router
			var ops op.Ops
			frame := func() { frameLayout(u, &r, &ops, size, scale) }
			frame()
			beforeH, beforeV := u.catalogTable.Horizontal, u.catalogTable.Vertical
			u.openAliasDialog("org.example.app", false, &u.catalogAdd)
			frame()
			frame()
			if u.catalogTable.Horizontal != beforeH || u.catalogTable.Vertical != beforeV {
				t.Fatal("彈窗改變背景表格捲動位置")
			}
			bounds, ok := choiceLabels(r.AppendSemantics(nil))["雙擊確定"]
			if !ok {
				t.Fatalf("缺少保存按鈕 %v/%v", size, scale)
			}
			var measure op.Ops
			g := layout.Context{Ops: &measure, Constraints: layout.Constraints{Max: image.Pt(bounds.Dx(), 1000)}, Metric: unit.Metric{PxPerDp: scale, PxPerSp: scale}}
			d := u.text("雙擊確定")(g)
			if !(image.Rectangle{Min: bounds.Min, Max: bounds.Min.Add(d.Size)}).In(image.Rectangle{Max: size}) {
				t.Fatalf("保存按鈕超出 %v/%v", size, scale)
			}
		}
	}
}

func TestGitHubConflictRadioChoosesExactlyOneGlobalAlias(t *testing.T) {
	u := layoutFixture()
	c := catalog.Conflict{ID: "org.example.app", Local: "本機", Options: []string{"遠端甲", "遠端乙"}}
	u.snapshot.Features.Confirmation = &application.FeatureConfirmation{Token: "fixed-alias", Kind: "github-sync", Title: "同步確認", Expires: time.Now().Add(time.Minute), Conflicts: []catalog.Conflict{c}}
	var r input.Router
	var ops op.Ops
	frameLayout(u, &r, &ops, image.Pt(1200, 900), 1)
	text := semanticText(r.AppendSemantics(nil))
	for _, value := range []string{"本機", "遠端甲", "遠端乙"} {
		if !strings.Contains(text, value) {
			t.Fatal("沒有完整顯示衝突選項", text)
		}
	}
	u.featureChoices[c.ID].Value = catalog.ConflictKey(c, "遠端乙")
	_, _, cmd := u.confirmationActions()
	if len(cmd.Choices) != 1 || !cmd.Choices[catalog.ConflictKey(c, "遠端乙")] {
		t.Fatal(cmd.Choices)
	}
	u.snapshot.Features.Confirmation.Token = "another-token"
	frameLayout(u, &r, &ops, image.Pt(1200, 900), 1)
	if u.featureChoices[c.ID].Value != "" {
		t.Fatal("新確認沿用上一份選擇")
	}
}

func TestLegacyAliasPopupCancelKeepsAllCandidatesAndSaveHasNoLocale(t *testing.T) {
	u := layoutFixture()
	u.navigate(catalogPage)
	id := "org.example.app"
	u.snapshot.Features.Catalog = catalog.Document{Format: 2, LegacyAliases: map[string][]string{id: {"名稱甲", "名稱乙"}}}
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25) }
	frame()
	frame()
	if !u.aliasDialog.open || len(u.aliasDialog.options) != 2 {
		t.Fatal("首次舊資料未要求確認")
	}
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	frame()
	if u.aliasDialog.open || len(s.commands) != 0 || len(u.snapshot.Features.Catalog.LegacyAliases[id]) != 2 {
		t.Fatal("取消改掉舊資料")
	}
	u.catalogEdit[id].Click()
	frame()
	u.aliasDialog.options["名稱乙"].Click()
	frame()
	u.catalogSave.Click()
	frame()
	u.catalogSave.Click()
	frame()
	if u.aliasDialog.open || len(s.commands) != 1 || s.commands[0].Package != id || s.commands[0].Text != "名稱乙" || s.commands[0].Locale != "" {
		t.Fatal(s.commands)
	}
}

func TestAddingExistingAppKeepsLegacyChoicesAvailable(t *testing.T) {
	u := layoutFixture()
	u.navigate(catalogPage)
	id := "org.example.app"
	u.snapshot.Features.Catalog = catalog.Document{Format: 2, LegacyAliases: map[string][]string{id: {"名稱甲", "名稱乙"}}}
	u.openAliasDialog("", true, &u.catalogAdd)
	u.catalogID.SetText(id)
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25) }
	frame()
	if len(u.aliasDialog.options) != 2 {
		t.Fatal("新增輸入既有 App 未提供舊名稱選項")
	}
	u.aliasDialog.options["名稱甲"].Click()
	frame()
	u.catalogSave.Click()
	frame()
	u.catalogSave.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Package != id || s.commands[0].Text != "名稱甲" {
		t.Fatal(s.commands)
	}
}

func TestClearingAliasRestoresFocusWhenItsTableRowDisappears(t *testing.T) {
	u := layoutFixture()
	u.navigate(catalogPage)
	id := "org.example.app"
	u.snapshot.Features.Catalog = catalog.Document{Format: 2, Aliases: map[string]string{id: "名稱"}}
	u.Service = &recordingActions{accept: true}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1080), 1) }
	frame()
	u.openAliasDialog(id, false, u.catalogEdit[id])
	frame()
	u.catalogAlias.SetText("")
	u.catalogSave.Click()
	frame()
	u.catalogSave.Click()
	frame()
	u.snapshot.Features.Catalog.Aliases[id] = ""
	frame()
	frame()
	if u.aliasDialog.open || !r.Source().Focused(&u.catalogAdd) || len(u.catalogEntries()) != 0 {
		t.Fatal("清除後焦點仍停在消失的表格列")
	}
}

func TestAliasDialogPreservesScrolledTableOnBothAxes(t *testing.T) {
	u := layoutFixture()
	u.navigate(catalogPage)
	u.snapshot.Features.Catalog = catalog.Document{Format: 2, Aliases: map[string]string{}}
	for i := range 100 {
		u.snapshot.Features.Catalog.Aliases[fmt.Sprintf("org.example.item%03d", i)] = fmt.Sprintf("自訂名稱 %d", i)
	}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25) }
	frame()
	u.catalogTable.Horizontal.Offset = 120
	u.catalogTable.Vertical.First, u.catalogTable.Vertical.Offset = 12, 7
	frame()
	horizontal, vertical := u.catalogTable.Horizontal, u.catalogTable.Vertical
	if horizontal.OffsetAbs == 0 || vertical.First != 12 {
		t.Fatal("未建立雙軸捲動測試情境", horizontal, vertical)
	}
	u.openAliasDialog("org.example.item012", false, &u.catalogAdd)
	frame()
	frame()
	if u.catalogTable.Horizontal != horizontal || u.catalogTable.Vertical != vertical {
		t.Fatal("開啟彈窗改變表格已捲動的位置")
	}
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	frame()
	if u.aliasDialog.open || u.catalogTable.Horizontal != horizontal || u.catalogTable.Vertical != vertical {
		t.Fatal("關閉彈窗沒有維持原表格閱讀位置")
	}
}

func TestFirstLegacyAliasDialogBlocksQueuedBackgroundActionsAndRestoresFocus(t *testing.T) {
	u := layoutFixture()
	u.navigate(catalogPage)
	u.snapshot.Features.Catalog = catalog.Document{Format: 2, LegacyAliases: map[string][]string{"org.example.app": {"名稱甲", "名稱乙"}}}
	s := &recordingActions{accept: true}
	u.Service = s
	u.githubSave.Click()
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1080), 1) }
	frame()
	frame()
	if !u.aliasDialog.open || len(s.commands) != 0 || !r.Source().Focused(&u.aliasDialog.cancel) {
		t.Fatal("首次舊別名彈窗未隔離背景事件或未取得焦點", s.commands)
	}
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	frame()
	frame()
	if u.aliasDialog.open || len(s.commands) != 0 || !r.Source().Focused(&u.catalogAdd) {
		t.Fatal("關閉首次彈窗後送出背景事件或未恢復焦點", s.commands)
	}
}
