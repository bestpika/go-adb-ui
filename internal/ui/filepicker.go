package ui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/x/explorer"
)

type pickResult struct {
	tool, path, original string
	err                  error
}

func selectedExecutable(file io.ReadCloser, err error) (path string, result error) {
	return selectedLocalFile(file, err, ".exe")
}

func selectedLocalFile(file io.ReadCloser, err error, extension string) (path string, result error) {
	if file != nil {
		defer func() {
			if e := file.Close(); result == nil && e != nil {
				path = ""
				result = e
			}
		}()
	}
	if err != nil {
		return "", err
	}
	if file == nil {
		return "", fmt.Errorf("選檔未回傳檔案")
	}
	named, ok := file.(interface{ Name() string })
	if !ok {
		return "", fmt.Errorf("選取的檔案不提供本機路徑")
	}
	path = named.Name()
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), extension) || strings.ContainsAny(path, "\x00\r\n") {
		return "", fmt.Errorf("請選取本機 %s 完整路徑", extension)
	}
	info, e := os.Stat(path)
	if e != nil {
		return "", e
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("選取目標不是一般檔案")
	}
	return path, nil
}

func (u *Window) startFileSelection(tool string) {
	if tool != "adb" && tool != "html" && tool != "tools" {
		return
	}
	if u.pickBusy {
		u.localMessage = "已有選檔視窗開啟，請先完成或取消"
		return
	}
	if u.snapshot.Closing != nil {
		return
	}
	if u.pickFile == nil || u.pickResults == nil {
		u.localMessage = "原生選檔尚未就緒，可貼上完整路徑"
		return
	}
	u.pickBusy = true
	choose, results, done := u.pickFile, u.pickResults, u.pickDone
	if tool == "html" {
		choose = u.pickHTML
		if choose == nil {
			u.pickBusy = false
			return
		}
	}
	if tool == "tools" {
		choose = u.pickFolder
		if choose == nil {
			u.pickBusy = false
			return
		}
	}
	original := u.adb.Text()
	if tool == "html" {
		original = u.importLocalPath.Text()
	}
	if tool == "tools" {
		original = u.toolsRoot.Text()
	}
	var invalidate func()
	if u.Window != nil {
		invalidate = u.Window.Invalidate
	}
	go func() {
		path, err := choose()
		select {
		case results <- pickResult{tool: tool, path: path, original: original, err: err}:
			select {
			case <-done:
				return
			default:
			}
			if invalidate != nil {
				invalidate()
			}
		case <-done:
		}
	}()
}

func (u *Window) receiveFileSelection() {
	select {
	case result := <-u.pickResults:
		u.pickBusy = false
		if u.snapshot.Closing != nil {
			return
		}
		if errors.Is(result.err, explorer.ErrUserDecline) {
			u.localMessage = "已取消選檔，原路徑不變"
			return
		}
		if result.err != nil {
			u.localMessage = "選檔失敗，原路徑不變：" + result.err.Error()
			return
		}
		want := result.tool + ".exe"
		if result.tool == "html" {
			if u.importLocalPath.Text() != result.original {
				u.localMessage = "選檔期間路徑已編輯，保留目前輸入"
				return
			}
			if !filepath.IsAbs(result.path) || !strings.EqualFold(filepath.Ext(result.path), ".html") {
				u.localMessage = "請選取 HTML 完整路徑"
				return
			}
			u.importLocalPath.SetText(result.path)
			u.localMessage = "已填入 HTML 路徑，請另按預覽；尚未匯入"
			return
		}
		if result.tool == "tools" {
			if u.toolsRoot.Text() != result.original {
				u.localMessage = "選擇期間目錄已編輯，保留目前輸入"
				return
			}
			if !filepath.IsAbs(result.path) {
				u.localMessage = "工具目錄須為完整路徑"
				return
			}
			u.toolsRoot.SetText(result.path)
			u.localMessage = "已填入工具根目錄，請另按保存；不搬移既有檔案"
			return
		}
		if !strings.EqualFold(filepath.Base(result.path), want) {
			u.localMessage = "請選取 " + want + "；原路徑不變"
			return
		}
		switch result.tool {
		case "adb":
			if u.adb.Text() != result.original {
				u.localMessage = "選檔期間 ADB 路徑已編輯，保留目前輸入"
				return
			}
			u.adb.SetText(result.path)
		default:
			return
		}
		u.localMessage = "已填入 " + want + "；尚未執行或保存，請另按驗證保存"
	default:
	}
}
