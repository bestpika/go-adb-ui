package ui

import (
	"gioui.org/layout"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

const (
	settingsConnection = iota
	settingsTools
	settingsSampling
	settingsAppearance
	settingsGitHub
)

var settingsCategories = []string{"連線", "工具", "採樣與安全", "外觀與隱私", "GitHub 同步"}

var settingsPages = []int{5, 6, 7, appearancePage, githubPage}

func (u *Window) showSettings(category int) { u.navigate(settingsPages[category]) }
func (u *Window) unifiedSettingsRows(v application.View) []layout.Widget {
	switch u.page {
	case 6:
		return u.settingsRows(v)
	case 7:
		return u.tuningRows()
	case appearancePage:
		return u.privacyRows()
	case githubPage:
		return u.githubRows()
	default:
		return u.connectionRows()
	}
}
func (u *Window) githubStatus() layout.Widget {
	f := u.snapshot.Features
	credential := "PAT：未設定"
	if f.PATSet {
		credential = "PAT：已保存"
	}
	state := ""
	if f.SyncStatus != "" {
		state = statusLabel(f.SyncStatus)
	}
	return u.text(statusParts(credential, state, f.SyncDetail))
}
func (u *Window) githubRows() []layout.Widget {
	return []layout.Widget{
		u.helpHeading("github-settings", "GitHub 同步", "PAT 由目前 Windows 帳號保護並綁定儲存庫與檔案；已保存不代表已驗證。啟動只下載合併，手動同步經確認才上傳 App ID、語系、原名與別名，不傳手機識別、logcat 或網址。變更設定須明確保存。"),
		u.columns(u.editor(&u.githubRepo, "儲存庫", "owner/repo"), u.editor(&u.githubFile, "JSON 相對檔案路徑", "app-names.json")), u.editor(&u.githubPAT, "新的 PAT，留空保留已保存憑證", "指定儲存庫的 Contents 讀寫權限"), u.actionBar("github", []barAction{{button: &u.githubSave, icon: iconSave, label: "保存 GitHub 設定", primary: true}}, []barAction{{button: &u.githubSync, icon: iconRefresh, label: "手動雙向同步"}}), u.githubStatus(), u.note("公開儲存庫與 Git 歷史可能保留 App 名稱及個人別名。"),
	}
}
