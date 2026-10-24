package diagnostics

import (
	"fmt"
	"golang.org/x/sys/windows"
	"runtime"
	"unsafe"
)

// ShowError uses the operating system dialog so startup errors remain visible
// in a windowsgui executable, even before Gio has a functioning event loop.
func ShowError(err error) error {
	message, e := windows.UTF16PtrFromString("Go ADB UI 無法啟動或已停止。\r\n\r\n" + err.Error() + "\r\n\r\n原資料不會自動刪除。請檢查設定、資料目錄及日誌。")
	if e != nil {
		return e
	}
	title, _ := windows.UTF16PtrFromString("Go ADB UI — 啟動錯誤")
	proc := windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")
	if e = proc.Find(); e != nil {
		return e
	}
	result, _, callErr := proc.Call(0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x10|0x10000)
	runtime.KeepAlive(message)
	runtime.KeepAlive(title)
	if result == 0 {
		return fmt.Errorf("無法顯示錯誤視窗：%w", callErr)
	}
	return nil
}
