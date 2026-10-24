package ui

import (
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/op"
	"gioui.org/widget"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

func TestDoubleConfirmRequiresSameTargetWithinInterval(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name, second string
		delay        time.Duration
		accept       bool
	}{
		{"同目標", "one", 100 * time.Millisecond, true},
		{"逾時", "one", confirmInterval + time.Millisecond, false},
		{"時間倒退", "one", -time.Millisecond, false},
		{"換目標", "two", time.Millisecond, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var g doubleConfirm
			if g.accept(now, "one") || g.accept(now.Add(tc.delay), tc.second) != tc.accept {
				t.Fatal("雙擊條件不符")
			}
			g.reset()
			if g.accept(now, "one") {
				t.Fatal("取消後沿用第一擊")
			}
		})
	}
}

func TestConfirmationPointerKeyboardAndHeldKey(t *testing.T) {
	for _, mode := range []string{"pointer", "keyboard"} {
		t.Run(mode, func(t *testing.T) {
			u := layoutFixture()
			s := &recordingActions{accept: true}
			u.Service = s
			u.snapshot.Features.Confirmation = &application.FeatureConfirmation{Token: "fixed", Kind: "reclaim", Title: "整理資料庫？", Expires: time.Now().Add(time.Minute)}
			var r input.Router
			var ops op.Ops
			frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
			frame()
			frame()
			if mode == "pointer" {
				clickSemantic(t, &r, "雙擊確定", frame)
			} else {
				r.Source().Execute(key.FocusCmd{Tag: &u.featureConfirm})
				frame()
				for range 6 {
					r.Queue(key.Event{Name: key.NameReturn, State: key.Press})
					frame()
				}
				if len(s.commands) != 0 {
					t.Fatal("長按派發了操作")
				}
				r.Queue(key.Event{Name: key.NameReturn, State: key.Release})
				frame()
				frame()
			}
			if len(s.commands) != 0 {
				t.Fatal("首擊派發了操作")
			}
			if mode == "pointer" {
				clickSemantic(t, &r, "請再點一下確定", frame)
			} else {
				pressPopupKey(&r, key.NameReturn, frame)
			}
			if len(s.commands) != 1 || s.commands[0].Text != "fixed" || !s.commands[0].Confirmed {
				t.Fatal(s.commands)
			}
			u.featureConfirm.Click()
			frame()
			if len(s.commands) != 1 {
				t.Fatal("重複派發")
			}
		})
	}
}

func TestConfirmationChangedTokenTargetOrChoiceResetsFirstClick(t *testing.T) {
	for _, change := range []string{"token", "target", "expiry"} {
		t.Run(change, func(t *testing.T) {
			u := layoutFixture()
			s := &recordingActions{accept: true}
			u.Service = s
			u.snapshot.StopConfirmation = &application.StopConfirmation{Token: "one", Serial: "serial", Package: "org.example.one", Foreground: true, Protected: true, Expires: time.Now().Add(time.Minute)}
			var r input.Router
			var ops op.Ops
			frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
			frame()
			frame()
			u.confirmStop.Click()
			frame()
			switch change {
			case "token":
				u.snapshot.StopConfirmation.Token = "two"
			case "target":
				u.snapshot.StopConfirmation.Package = "org.example.two"
			case "expiry":
				u.snapshot.StopConfirmation.Expires = time.Now().Add(-time.Second)
			}
			u.confirmStop.Click()
			frame()
			if len(s.commands) != 0 {
				t.Fatal("沿用舊首擊", s.commands)
			}
			text := semanticText(r.AppendSemantics(nil))
			if strings.Contains(text, "我仍同意") {
				t.Fatal("重複同意勾選不應存在")
			}
		})
	}
}

func TestImportPopupKeepsOriginalPageAndBackCancelsPreview(t *testing.T) {
	u := layoutFixture()
	fixtureRoute(u, appsPage)
	s := &recordingActions{accept: true}
	u.Service = s
	u.installedSearch.SetText("遊戲")
	page, serial := u.page, u.activeTab
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
	frame()
	frame()
	u.importOpen.Click()
	u.scan.Click()
	frame()
	frame()
	if !u.importExpanded || u.page != page || u.activeTab != serial || u.installedSearch.Text() != "遊戲" || len(s.commands) != 0 {
		t.Fatal("開匯入不應跳頁或派發背景操作", s.commands)
	}
	u.snapshot.Features.Confirmation = &application.FeatureConfirmation{Token: "import", Kind: "name-import", Title: "預覽", Expires: time.Now().Add(time.Minute)}
	frame()
	frame()
	u.featureConfirm.Click()
	frame()
	u.importBack.Click()
	frame()
	if !u.importExpanded || len(s.commands) != 1 || s.commands[0].Kind != "cancel-feature" || !u.confirmGesture.first.IsZero() {
		t.Fatal("返回應撤銷預覽並保留來源", s.commands)
	}
	u.snapshot.Features.Confirmation = nil
	frame()
	u.importClose.Click()
	frame()
	frame()
	if u.importExpanded || u.page != page || u.installedSearch.Text() != "遊戲" {
		t.Fatal("取消改變原頁")
	}
}

func TestConfirmationChoiceAndDraftChangesRequireNewDoubleClick(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	u.snapshot.Features.Confirmation = &application.FeatureConfirmation{Token: "choices", Kind: "github-sync", Title: "選取名稱", Expires: time.Now().Add(time.Minute)}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
	frame()
	frame()
	u.featureChoices["app"] = &widget.Enum{Value: "one"}
	u.featureConfirm.Click()
	frame()
	u.featureChoices["app"].Value = "two"
	frame()
	u.featureChoices["app"].Value = "one"
	frame()
	u.featureConfirm.Click()
	frame()
	if len(s.commands) != 0 {
		t.Fatal("選項改變仍沿用首擊")
	}
	u.featureConfirm.Click()
	frame()
	if len(s.commands) != 1 || !s.commands[0].Choices["one"] {
		t.Fatal(s.commands)
	}
	u.snapshot.Features.Confirmation = nil
	frame()
	u.openAliasDialog("org.example.app", false, &u.catalogAdd)
	u.catalogAlias.SetText("第一個")
	frame()
	u.catalogSave.Click()
	frame()
	if len(s.commands) != 1 {
		t.Fatal("別名首擊保存")
	}
	u.catalogAlias.SetText("第二個")
	frame()
	u.catalogSave.Click()
	frame()
	if len(s.commands) != 1 {
		t.Fatal("別名改值仍沿用首擊")
	}
	u.catalogSave.Click()
	frame()
	if len(s.commands) != 2 || s.commands[1].Text != "第二個" {
		t.Fatal(s.commands)
	}
}

func TestBlockedExitRequiresDoubleConfirmationAndLocksAfterSend(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	u.snapshot.Closing = &application.ClosingState{Phase: "blocked", Message: "尚有待復原"}
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25) }
	frame()
	frame()
	u.exitForce.Click()
	frame()
	if len(s.commands) != 0 {
		t.Fatal("首擊不應離開")
	}
	u.exitForce.Click()
	frame()
	u.exitForce.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "exit-force" || !s.commands[0].Confirmed {
		t.Fatal(s.commands)
	}
}
