package ui

import (
	"gioui.org/layout"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

func (u *Window) showsConnectionSettings() bool {
	if u.devicesOpen {
		return false
	}
	if u.page == 5 {
		return u.settingsCategory == settingsConnection
	}
	if u.page != homePage {
		return false
	}
	for _, v := range u.snapshot.Devices {
		if v.State != "disconnected" {
			return false
		}
	}
	return true
}

func (u *Window) updateActiveADB(gtx layout.Context) {
	visible := u.showsConnectionSettings()
	if !visible {
		u.connectionCheckVisible = false
		return
	}
	if u.configureTools.Clicked(gtx) && u.snapshot.ActiveADB.Status == "failed" {
		u.showSettings(settingsTools)
		return
	}
	key := u.snapshot.ActiveADBKey
	if key != "" && (!u.connectionCheckVisible || u.connectionCheckKey != key) {
		if u.send(application.Command{Kind: "check-active-adb", RequestID: key}) {
			u.connectionCheckVisible, u.connectionCheckKey = true, key
		}
	}
}

func (u *Window) activeADBRows() []layout.Widget {
	c := u.snapshot.ActiveADB
	rows := []layout.Widget{u.helpHeading("active-adb", "生效中的 ADB", "進入連線分類時主動核對目前使用中的 ADB 檔案與版本，不連接手機、不保存設定；與工具分類尚未保存的草稿分開。最後偵測時間只代表當時結果。")}
	if c.Path != "" {
		rows = append(rows, u.note("生效路徑："+c.Path))
	}
	if c.Status == "" || c.Status == "pending" {
		rows = append(rows, u.text("等待偵測生效中的 ADB"))
	} else {
		rows = append(rows, u.text(c.Detail))
	}
	if c.Version != "" {
		rows = append(rows, u.text(c.Version))
	}
	if !c.At.IsZero() {
		rows = append(rows, u.note("最後偵測："+c.At.Local().Format("15:04:05")))
	}
	if c.Status == "failed" {
		rows = append(rows, u.iconAction(&u.configureTools, iconNext, "前往工具設定", "前往工具分類；不自動保存或取消下載", false, false))
	}
	return rows
}
