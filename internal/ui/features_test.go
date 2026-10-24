package ui

import (
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/widget"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"image"
	"strings"
	"testing"
	"time"
)

func TestPopupPreservesPageDraftAndBlocksOutsideAndBackground(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, 6)
	s := &recordingActions{accept: true}
	u.Service = s
	u.adb.SetText("未保存路徑.exe")
	u.githubRepo.SetText("未保存儲存庫")
	u.snapshot.Features.Confirmation = &application.FeatureConfirmation{Token: "fixed", Kind: "trace", Title: "追蹤確認", Lines: []string{"只保存開始後的新紀錄"}, Expires: time.Now().Add(time.Minute)}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1484, 900), 1) }
	frame()
	frame()
	if !r.Source().Focused(&u.featureCancel) {
		t.Fatal("cancel not default focus")
	}
	page := u.page
	position := u.list.Position
	// The left sidebar is outside the centered dialog. Pointer clicks must stop here.
	r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(30, 400)}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(30, 400)})
	frame()
	frame()
	if u.snapshot.Features.Confirmation == nil || len(s.commands) != 0 || u.page != page || u.list.Position.First != position.First || u.adb.Text() != "未保存路徑.exe" {
		t.Fatal("outside changed page or confirmation")
	}
	u.scan.Click()
	frame()
	if len(s.commands) != 0 {
		t.Fatal("background action dispatched")
	}
	u.featureConfirm.Click()
	frame()
	if len(s.commands) != 0 {
		t.Fatal("unconsented confirmation")
	}
	u.featureConfirm.Click()
	frame()
	u.featureConfirm.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Text != "fixed" || !s.commands[0].Confirmed {
		t.Fatalf("not pinned/once: %+v", s.commands)
	}
	u.snapshot.Features.Confirmation.Token = "next"
	frame()
	if !u.confirmGesture.first.IsZero() || u.confirmationSent != "" {
		t.Fatal("consent reused")
	}
	r.Queue(key.Event{Name: key.NameEscape, State: key.Press})
	frame()
	if len(s.commands) != 2 || s.commands[1].Kind != "cancel-feature" {
		t.Fatal("Escape did not cancel")
	}
	if u.githubRepo.Text() != "未保存儲存庫" {
		t.Fatal("draft lost")
	}
}
func TestGitHubSyncRejectsUnsavedDestinationOrSecret(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, catalogPage)
	s := &recordingActions{accept: true}
	u.Service = s
	u.snapshot.Settings.GitHubRepo = "owner/repo"
	u.snapshot.Settings.GitHubFile = "names.json"
	u.githubRepo.SetText("other/repo")
	u.githubFile.SetText("names.json")
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1200, 900), 1) }
	u.githubSync.Click()
	frame()
	if len(s.commands) != 0 || !strings.Contains(u.localMessage, "先保存") {
		t.Fatal("unsaved destination used")
	}
	u.githubRepo.SetText("owner/repo")
	u.githubPAT.SetText("PRIVATE_DRAFT")
	u.githubSync.Click()
	frame()
	if len(s.commands) != 0 {
		t.Fatal("unsaved PAT used")
	}
	u.githubPAT.SetText("")
	u.githubSync.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "prepare-github-sync" {
		t.Fatal(s.commands)
	}
}

func TestExternalMultiSelectionAndCatalogAliasEditorAreIsolated(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, externalPage)
	s := &recordingActions{accept: true}
	u.Service = s
	v := u.current()
	u.traceAll.Value = false
	u.traceSelected["org.example.game"] = &widget.Bool{Value: true}
	u.traceSelected["org.example.second"] = &widget.Bool{Value: true}
	u.controlSelected["org.example.other"] = &widget.Bool{Value: true}
	u.snapshot.Settings.ControlLists[scope(v)] = []string{"org.example.other"}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1200, 900), 1) }
	u.traceStart.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "prepare-trace" || s.commands[0].All || len(s.commands[0].Packages) != 2 || s.commands[0].Serial != v.Serial {
		t.Fatal(s.commands)
	}
	u.navigate(catalogPage)
	alias := "我的名稱"
	u.snapshot.Features.Catalog = catalog.Document{Format: 1, Entries: []catalog.Entry{{ID: "org.example.game", Locale: "zh-TW", Name: "原始名稱", Alias: &alias, Source: "GitHub"}}}
	b := new(widget.Clickable)
	u.openAliasDialog("org.example.game", false, b)
	frame()
	if u.catalogID.Text() != "org.example.game" || u.catalogAlias.Text() != alias {
		t.Fatal("alias draft not loaded")
	}
	u.catalogAlias.SetText("新名稱")
	u.catalogSave.Click()
	frame()
	u.catalogSave.Click()
	frame()
	if len(s.commands) != 2 || s.commands[1].Kind != "catalog-alias" || s.commands[1].Text != "新名稱" || s.commands[1].Locale != "" {
		t.Fatal(s.commands)
	}
	if !u.controlSelected["org.example.other"].Value || !u.traceSelected["org.example.second"].Value {
		t.Fatal("selections crossed features")
	}
}
func TestAllConfirmationKindsHavePopupAndVisibleFooter(t *testing.T) {
	for _, size := range []image.Point{image.Pt(680, 480), image.Pt(1484, 900)} {
		for _, scale := range []float32{1, 1.5, 2} {
			u := layoutFixture()
			fixtureRoute(u, 6)
			u.snapshot.Features.Confirmation = &application.FeatureConfirmation{Token: "fixed", Kind: "github-sync", Title: "同步確認", Lines: []string{strings.Repeat("完整目標與風險說明 ", 1000)}, Expires: time.Now().Add(time.Minute)}
			var r input.Router
			var ops op.Ops
			frameLayout(u, &r, &ops, size, scale)
			frameLayout(u, &r, &ops, size, scale)
			text := semanticText(r.AppendSemantics(nil))
			if !strings.Contains(text, "取消") || !strings.Contains(text, "雙擊確定") {
				t.Fatalf("footer missing %v %.1f", size, scale)
			}
		}
	}
}
