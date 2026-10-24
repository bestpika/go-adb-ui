package ui

import "gioui.org/layout"

func (u *Window) toolRootRows() []layout.Widget {
	root, _ := u.snapshot.Settings.ToolDirectory()
	status := "已保存"
	if u.toolsRoot.Text() != root {
		status = "草稿未保存，尚未生效"
	}
	return []layout.Widget{u.helpHeading("tool-directory", "工具根目錄", "預設為應用程式旁的 tools。更改只影響後續下載，既有工具、設定與資料不搬移。無寫入權限時請另選目錄，不要求管理員或自動換位置。下載包及暫存完成即清除，只保留工具與授權。"), u.note(status), u.editor(&u.toolsRoot, "工具根目錄", "完整目錄路徑"), u.actions(u.iconButton(&u.pickToolsRoot, iconFolder, "選取工具根目錄"), u.iconButton(&u.saveToolsRoot, iconSave, "保存工具根目錄"))}
}
