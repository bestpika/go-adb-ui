package ui

import (
	"errors"
	"fmt"
	"runtime"

	"gioui.org/x/explorer"
	"golang.org/x/sys/windows"
)

// Gio's official explorer uses the Windows native picker, without a parent
// owner for ChooseFile. The main window and emergency button remain responsive.
// v0.10.3 maps both cancellation and native-dialog errors to ErrUserDecline;
// query the thread-local extended error before releasing this OS thread.
func chooseExecutable(files *explorer.Explorer) (string, error) {
	return chooseLocalFile(files, ".exe")
}

func chooseHTML(files *explorer.Explorer) (string, error) {
	return chooseLocalFile(files, ".html")
}

func chooseLocalFile(files *explorer.Explorer, extension string) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	extended := windows.NewLazySystemDLL("comdlg32.dll").NewProc("CommDlgExtendedError")
	if err := extended.Find(); err != nil {
		return "", err
	}
	file, err := files.ChooseFile(extension)
	if errors.Is(err, explorer.ErrUserDecline) {
		code, _, _ := extended.Call()
		if code != 0 {
			err = fmt.Errorf("Windows 選檔失敗，錯誤碼 0x%X", code)
		}
	}
	return selectedLocalFile(file, err, extension)
}
