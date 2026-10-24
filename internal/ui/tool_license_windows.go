package ui

import "golang.org/x/sys/windows"

func openPlayPackage(pkg string) error {
	verb, _ := windows.UTF16PtrFromString("open")
	url, _ := windows.UTF16PtrFromString("https://play.google.com/store/apps/details?id=" + pkg)
	return windows.ShellExecute(0, verb, url, nil, nil, windows.SW_SHOWNORMAL)
}

func openToolLicense() error {
	verb, _ := windows.UTF16PtrFromString("open")
	url, _ := windows.UTF16PtrFromString("https://developer.android.com/studio/terms")
	return windows.ShellExecute(0, verb, url, nil, nil, windows.SW_SHOWNORMAL)
}
