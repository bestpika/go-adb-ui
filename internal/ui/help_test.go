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
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

func semanticText(nodes []input.SemanticNode) string {
	var text strings.Builder
	for _, n := range nodes {
		text.WriteString(n.Desc.Label)
		text.WriteString("\n" + n.Desc.Description + "\n")
		text.WriteString(semanticText(n.Children))
	}
	return text.String()
}

func TestEditorPlaceholderAndLabel(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	frame := func() string {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: r.Source(), Constraints: layout.Constraints{Max: image.Pt(400, 160)}, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now()}
		u.applyTheme()
		u.editor(&u.search, "搜尋 App", "名稱或套件")(gtx)
		r.Frame(&ops)
		return semanticText(r.AppendSemantics(nil))
	}
	if text := frame(); !strings.Contains(text, "搜尋 App") || !strings.Contains(text, "名稱或套件") || u.search.Text() != "" {
		t.Fatal("空欄位應顯示標籤與提示，提示不得成為輸入值", text)
	}
	r.Source().Execute(key.FocusCmd{Tag: &u.search})
	frame()
	r.Queue(key.EditEvent{Text: "org.example.game"})
	text := frame()
	if !strings.Contains(text, "搜尋 App") || strings.Contains(text, "名稱或套件") || u.search.Text() != "org.example.game" {
		t.Fatal("填值後標籤須保留，提示隱藏且不干擾輸入", text, u.search.Text())
	}
	if len(s.commands) != 0 || s.emergency != 0 {
		t.Fatal("編輯不應派發操作", s)
	}
}

func TestHelpTooltipIsReadOnly(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	var r input.Router
	var ops op.Ops
	now := time.Now()
	visible, enabled := true, true
	const description = "只在啟動時偵測；手動偏好會記憶。"
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Source: r.Source(), Constraints: layout.Constraints{Max: image.Pt(240, 120)}, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: now}
		u.applyTheme()
		u.beginTooltips(gtx)
		if visible {
			ctx := gtx
			if !enabled {
				ctx = ctx.Disabled()
			}
			u.helpHeading("test-help", "主題", description)(ctx)
		}
		u.layoutTooltip(gtx)
		r.Frame(&ops)
	}
	frame()
	b := u.helpButtons["test-help"]
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(20, 30)})
	frame()
	now = now.Add(600 * time.Millisecond)
	frame()
	if u.tips.text != "查看說明" || !u.tips.byPointer {
		t.Fatal("說明應支援滑鼠提示", u.tips)
	}
	r.Queue(pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(20, 30)}, pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: f32.Pt(20, 30)})
	frame()
	r.Queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(200, 100)})
	frame()
	if u.helpButtons["test-help"] != b || u.helpText != description {
		t.Fatal("點擊說明應保留焦點與提示", u.tips)
	}
	r.Queue(key.Event{Name: key.NameReturn, State: key.Press}, key.Event{Name: key.NameReturn, State: key.Release})
	frame()
	if len(s.commands) != 0 || s.emergency != 0 {
		t.Fatal("說明圖示不可觸發手機操作", s)
	}
	enabled = false
	frame()
	if u.tips.text != "" {
		t.Fatal("停用後應清除說明")
	}
	visible = false
	frame()
	if u.tips.text != "" || len(u.tips.areas) != 0 {
		t.Fatal("離開後不可殘留提示")
	}
}

func TestConcisePageStatesStayVisible(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*Window)
		want  []string
	}{
		{"未保存", func(u *Window) { u.page = 7; u.tuningEditors[0].SetText("15") }, []string{"草稿未保存", "尚未生效"}},
		{"錯誤", func(u *Window) {
			u.snapshot.SettingsError = "設定保存失敗"
			u.snapshot.DatabaseError = "資料庫故障"
		}, []string{"設定保存失敗", "資料庫故障"}},
		{"待復原", func(u *Window) {
			u.page = 4
			u.snapshot.Pending = []playstore.Operation{{ID: "test", Device: "fixture-device-0", Status: "unknown"}}
		}, []string{"商店操作紀錄", "待處理", "fixture-device-0", "尚未確認", "核對手動啟用"}},
		{"商店風險", func(u *Window) {
			u.snapshot.StoreConfirmation = &application.StoreConfirmation{Token: "test", Serial: "fixture-usb-0", Game: "org.example.game", Expires: time.Now().Add(time.Minute)}
		}, []string{"com.android.vending", "內購", "授權", "領獎", "斷線", "當機", "我了解風險"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := layoutFixture()
			tc.setup(u)
			var r input.Router
			var ops op.Ops
			frameLayout(u, &r, &ops, image.Pt(1920, 1080), 1.25)
			text := semanticText(r.AppendSemantics(nil))
			for _, want := range tc.want {
				if !strings.Contains(text, want) {
					t.Fatalf("重要狀態不可只放工具提示，缺少 %q：%s", want, text)
				}
			}
		})
	}
}
