package app

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

func Lock(directory string) (func(), error) {
	if e := os.MkdirAll(directory, 0700); e != nil {
		return nil, e
	}
	p, e := windows.UTF16PtrFromString(filepath.Join(directory, "instance.lock"))
	if e != nil {
		return nil, e
	}
	h, e := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return nil, fmt.Errorf("已有執行個體或無法鎖定資料目錄：%w", e)
	}
	return func() { windows.CloseHandle(h) }, nil
}

// LockAccount prevents normal windows from opening separate data directories
// under the same Windows account. Smoke tests deliberately use only Lock(dir).
func LockAccount() (func(), error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return lockNamed(`Global\GoAdbUI-` + user.User.Sid.String())
}
func lockNamed(value string) (func(), error) {
	name, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		if h != 0 {
			windows.CloseHandle(h)
		}
		if err == windows.ERROR_ALREADY_EXISTS {
			return nil, fmt.Errorf("此 Windows 帳號已有 Go ADB UI 執行個體；不會開啟第二份")
		}
		return nil, err
	}
	return func() { windows.CloseHandle(h) }, nil
}
