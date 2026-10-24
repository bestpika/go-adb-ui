package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/op"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/appname"
)

func importedTestIcon(t *testing.T) []byte {
	t.Helper()
	im := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			im.SetNRGBA(x, y, color.NRGBA{R: 90, G: 140, B: 210, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestNameImportSourcesPreviewAndBackgroundIsolation(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	serial := u.snapshot.Devices[0].Serial
	u.showHome()
	u.navigate(catalogPage)
	u.importExpanded = true
	u.importSerial = serial
	u.importLocalPath.SetText(`C:\exports\apps.html`)
	u.importDevicePath.SetText("/sdcard/Download/apps.html")
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(1920, 1000), 1.25) }
	frame()
	frame()
	text := semanticText(r.AppendSemantics(nil))
	if !strings.Contains(text, "匯入 HTML 名稱與圖示") || !strings.Contains(text, "選定來源裝置："+serial) {
		t.Fatal("匯入入口與完整來源識別必須可見", text)
	}
	label := importDeviceLabel(u.snapshot.Devices[0])
	if b := workspaceLabels(&r)[label]; b.Empty() || b.Dy() > 60 {
		t.Fatal("長裝置來源應維持單行按鈕", b)
	}
	u.importLocal.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "prepare-name-import" || s.commands[0].Text != u.importLocalPath.Text() {
		t.Fatal(s.commands)
	}
	// A failed request is acknowledged before the source controls can be reused.
	u.snapshot.Features.ImportRevision++
	u.snapshot.Features.CatalogError = "測試取檔失敗"
	frame()
	u.importDevice.Click()
	frame()
	if len(s.commands) != 2 || s.commands[1].Kind != "prepare-device-name-import" || s.commands[1].Serial != serial || s.commands[1].Text != u.importDevicePath.Text() {
		t.Fatal(s.commands)
	}
	u.snapshot.Features.Confirmation = &application.FeatureConfirmation{Kind: "name-import", Token: "preview", Title: "確認匯入 HTML 名稱與圖示", Expires: time.Now().Add(time.Minute), ImportPreview: []appname.ImportedEntry{{Package: "org.example.game", Name: "匯入遊戲", Icon: importedTestIcon(t)}}}
	frame()
	frame()
	if !r.Source().Focused(&u.featureCancel) || !strings.Contains(semanticText(r.AppendSemantics(nil)), "匯入遊戲") {
		t.Fatal("預覽必須顯示名稱並預設取消")
	}
	u.importLocal.Click()
	u.importDevices[serial].Click()
	u.featureConfirm.Click()
	frame()
	if len(s.commands) != 2 {
		t.Fatal("第一次確定或背景操作不得保存", s.commands)
	}
	u.featureConfirm.Click()
	frame()
	if len(s.commands) != 3 || s.commands[2].Kind != "confirm-feature" || s.commands[2].Text != "preview" || !s.commands[2].Confirmed {
		t.Fatal(s.commands)
	}
}
