package ui

import (
	"fmt"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

func (u *Window) updateNameImport(gtx layout.Context) {
	if u.importOpen.Clicked(gtx) {
		u.importSerial = u.current().Serial
		u.importExpanded = true
		u.importWaiting = false
		u.importFocusPending = true
		u.importReturn = &u.importOpen
		u.importList.Axis = layout.Vertical
		u.importList.Position = layout.Position{}
		return
	}
	if u.autoPlay.Clicked(gtx) {
		u.send(application.Command{Kind: "auto-play-names", Confirmed: !u.snapshot.Settings.AutoPlayNames})
	}
	if !u.importExpanded {
		return
	}
	if u.importFocusPending {
		gtx.Execute(key.FocusCmd{Tag: &u.importClose})
		u.importFocusPending = false
	}
	if u.importClose.Clicked(gtx) {
		u.closeNameImport()
		return
	}
	if u.importWaiting {
		if u.snapshot.Features.ImportRevision != u.importRevision && !u.snapshot.Features.ImportBusy {
			u.importWaiting = false
		}
		return
	}
	if u.importBrowse.Clicked(gtx) {
		u.startFileSelection("html")
	}
	if u.importLocal.Clicked(gtx) {
		u.importRevision = u.snapshot.Features.ImportRevision
		u.importWaiting = u.send(application.Command{Kind: "prepare-name-import", Text: u.importLocalPath.Text()})
	}
	for serial, b := range u.importDevices {
		if b.Clicked(gtx) {
			u.importSerial = serial
		}
	}
	if u.importDevice.Clicked(gtx) {
		u.importRevision = u.snapshot.Features.ImportRevision
		u.importWaiting = u.send(application.Command{Kind: "prepare-device-name-import", Serial: u.importSerial, Text: u.importDevicePath.Text()})
	}
}

func (u *Window) nameImportRows() []layout.Widget {
	return []layout.Widget{u.button(&u.importOpen, fmt.Sprintf("匯入 HTML 名稱與圖示 · 已保存 %d 個套件", u.snapshot.Features.ImportCount))}
}

func (u *Window) closeNameImport() {
	u.send(application.Command{Kind: "cancel-feature"})
	u.importExpanded, u.importWaiting = false, false
	u.confirmGesture.reset()
	u.modalReturnFocus = u.importReturn
}

func (u *Window) nameImportPanel(gtx layout.Context) layout.Dimensions {
	rows := u.nameImportSourceRows()
	if u.importWaiting {
		rows = []layout.Widget{u.text("正在取得並檢查匯出檔，尚未保存；可隨時取消。")}
	}
	if s := u.snapshot.Features.CatalogError; s != "" {
		rows = append(rows, u.text(s))
	}
	return u.dialogFrame(gtx, u.heading("匯入 HTML 名稱與圖示"), func(gtx layout.Context) layout.Dimensions {
		return material.List(u.theme, &u.importList).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, rows[i])
		})
	}, u.actions(u.button(&u.importClose, "取消")))
}

func (u *Window) nameImportSourceRows() []layout.Widget {
	rows := []layout.Widget{u.note("僅讀名稱與內嵌 PNG，不執行腳本、下載外部資產或採用啟停狀態；先預覽，雙擊確定後才保存，自訂名稱不覆寫。"), u.fields(u.editor(&u.importLocalPath, "本機 HTML 路徑", `C:\exports\apps.html`), u.actions(u.iconButton(&u.importBrowse, iconFolder, "選取 HTML"), u.button(&u.importLocal, "預覽本機 HTML")))}
	if u.importDevices == nil {
		u.importDevices = map[string]*widget.Clickable{}
	}
	var devices []layout.Widget
	for _, v := range u.snapshot.Devices {
		if !v.Opened || v.Connection == "" || v.State != "device" {
			continue
		}
		if u.importDevices[v.Serial] == nil {
			u.importDevices[v.Serial] = new(widget.Clickable)
		}
		devices = append(devices, u.tabChoice(u.importDevices[v.Serial], importDeviceLabel(v), u.importSerial == v.Serial))
	}
	rows = append(rows, u.note("ADB 來源：先選擇已開啟的裝置；僅讀目前使用者的共享儲存空間，手機原檔不刪除。"), u.actions(devices...), u.fields(u.editor(&u.importDevicePath, "手機 HTML 絕對路徑", "/sdcard/Download/apps.html"), u.button(&u.importDevice, "從選定裝置取得並預覽")))
	if u.importSerial != "" {
		rows = append(rows, u.note("選定來源裝置："+u.importSerial))
	}
	return rows
}

func importDeviceLabel(v application.View) string {
	return statusParts(abbreviated(v.Model, 12), abbreviated(v.Serial, 24), fmt.Sprintf("使用者 %d", v.Identity.User))
}
