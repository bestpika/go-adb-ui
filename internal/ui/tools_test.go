package ui

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/op"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/tooling"
)

func toolConfirmationFixture() *application.ToolConfirmation {
	s, _ := tooling.Lookup("adb")
	return &application.ToolConfirmation{Token: "download-one", Kind: s.Kind, Name: s.Name, Version: s.Version, URL: s.URL, SHA256: s.SHA256, LicenseURL: s.LicenseURL, Directory: `C:\Users\範例\AppData\Local\GoAdbUI\tools\adb`, PreviousPath: `C:\tools\adb.exe`, Expires: time.Now().Add(time.Minute)}
}

func TestToolDownloadUIConfirmationAndDraft(t *testing.T) {
	u := layoutFixture()
	s := &recordingActions{accept: true}
	u.Service = s
	u.page = 6
	u.adb.SetText("original.exe")
	var r input.Router
	var ops op.Ops
	frame := func() { frameLayout(u, &r, &ops, image.Pt(850, 600), 1.25) }
	u.downloadADB.Click()
	frame()
	if len(s.commands) != 1 || s.commands[0].Kind != "prepare-tool" || s.commands[0].Text != "adb" {
		t.Fatal(s.commands)
	}
	u.snapshot.ToolConfirmation = toolConfirmationFixture()
	frame()
	if !r.Source().Focused(&u.toolCancel) {
		t.Fatal("下載確認預設非取消")
	}
	u.toolConfirm.Click()
	frame()
	if len(s.commands) != 1 {
		t.Fatal("未同意即下載")
	}
	u.toolConfirm.Click()
	frame()
	u.toolConfirm.Click()
	frame()
	if len(s.commands) != 2 || s.commands[1].Kind != "confirm-tool" || !s.commands[1].Confirmed || s.commands[1].Text != "download-one" {
		t.Fatal(s.commands)
	}
	u.snapshot.ToolConfirmation.Token = "download-two"
	frame()
	if !u.confirmGesture.first.IsZero() || u.confirmationSent != "" {
		t.Fatal("沿用先前下載同意")
	}
	u.toolCancel.Click()
	frame()
	if s.commands[len(s.commands)-1].Kind != "cancel-tool-confirmation" {
		t.Fatal(s.commands)
	}
	u.snapshot.ToolConfirmation = nil
	u.snapshot.ToolDownload = &application.ToolDownload{ID: "download-one", Kind: "adb", Activated: true, Path: "new.exe"}
	u.receiveToolDownload()
	if u.adb.Text() != "new.exe" {
		t.Fatal("下載成功未同步路徑")
	}
}

func TestToolDownloadDoesNotOverwriteDraft(t *testing.T) {
	for _, mode := range []string{"edited", "other-token", "closing", "not-activated"} {
		t.Run(mode, func(t *testing.T) {
			u := layoutFixture()
			u.adb.SetText("original.exe")
			u.toolDraftToken, u.toolDraftKind, u.toolDraftText = "one", "adb", "original.exe"
			u.snapshot.ToolDownload = &application.ToolDownload{ID: "one", Kind: "adb", Path: "downloaded.exe", Activated: true}
			switch mode {
			case "edited":
				u.adb.SetText("user-draft.exe")
			case "other-token":
				u.snapshot.ToolDownload.ID = "other"
			case "closing":
				u.snapshot.Closing = &application.ClosingState{}
			case "not-activated":
				u.snapshot.ToolDownload.Activated = false
			}
			before := u.adb.Text()
			u.receiveToolDownload()
			if u.adb.Text() != before {
				t.Fatal("晚到下載覆蓋草稿")
			}
		})
	}
}

func TestToolDownloadLayoutStates(t *testing.T) {
	for _, dark := range []bool{false, true} {
		for _, size := range []image.Point{image.Pt(680, 480), image.Pt(1200, 780)} {
			for _, state := range []string{"confirm", "running", "canceling", "failed", "complete"} {
				u := layoutFixture()
				u.page = 6
				u.snapshot.Settings.Dark = dark
				if state == "confirm" {
					u.snapshot.ToolConfirmation = toolConfirmationFixture()
				} else {
					u.snapshot.ToolDownload = &application.ToolDownload{ID: "one", Kind: "adb", Name: "Android SDK Platform-Tools", Version: "37.0.1", Status: state, Phase: "測試下載狀態", Bytes: 4 << 20, Total: 8 << 20, Detail: "不變更原有工具路徑；完整檔案及授權會保留"}
				}
				var r input.Router
				var ops op.Ops
				for range 2 {
					d := frameLayout(u, &r, &ops, size, 1.25)
					if d.Size.X > size.X || d.Size.Y > size.Y {
						t.Fatal("版面超出視窗", dark, size, state, d)
					}
				}
			}
		}
	}
}

func TestToolDownloadScreenshots(t *testing.T) {
	dir := os.Getenv("GO_ADB_UI_SCREENSHOTS")
	if dir == "" {
		t.Skip("設定 GO_ADB_UI_SCREENSHOTS 才輸出隔離工具下載截圖")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		for _, size := range []image.Point{image.Pt(850, 600), image.Pt(1920, 1080)} {
			for _, state := range []string{"confirm", "confirm-bottom", "running"} {
				func() {
					w, err := headless.NewWindow(size.X, size.Y)
					if err != nil {
						t.Fatal(err)
					}
					defer w.Release()
					u := layoutFixture()
					u.page = 6
					u.snapshot.Settings.Dark = dark
					if state == "running" {
						u.snapshot.ToolDownload = &application.ToolDownload{ID: "one", Kind: "adb", Name: "Android SDK Platform-Tools", Version: "37.0.1", Status: "running", Phase: "下載中", Bytes: 4 << 20, Total: 8 << 20}
					} else {
						u.snapshot.ToolConfirmation = toolConfirmationFixture()
					}
					var r input.Router
					var ops op.Ops
					for range 2 {
						frameLayout(u, &r, &ops, size, 1.25)
					}
					if state == "confirm-bottom" {
						u.confirmList.ScrollToEnd = true
						u.confirmList.Position.BeforeEnd = false
						frameLayout(u, &r, &ops, size, 1.25)
					}
					if err := w.Frame(&ops); err != nil {
						t.Fatal(err)
					}
					img := image.NewRGBA(image.Rectangle{Max: size})
					if err := w.Screenshot(img); err != nil {
						t.Fatal(err)
					}
					file, err := os.Create(filepath.Join(dir, fmt.Sprintf("tool-%s-dark-%t-%dx%d.png", state, dark, size.X, size.Y)))
					if err != nil {
						t.Fatal(err)
					}
					err = png.Encode(file, img)
					closeErr := file.Close()
					if err != nil {
						t.Fatal(err)
					}
					if closeErr != nil {
						t.Fatal(closeErr)
					}
				}()
			}
		}
	}
}
