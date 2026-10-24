package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

func scope(v application.View) string { return fmt.Sprintf("%s/%d", v.Identity.ID, v.Identity.User) }

func (u *Window) connectionHelp() layout.Widget {
	return u.section(u.helpHeading("usb", "連接 Android", "開啟開發人員選項與 USB 偵錯，解鎖手機並允許這台電腦。Wi-Fi 請至連線設定；ADB 請至工具設定。名稱與圖示可離線匯入 HTML。"),
		u.text("USB 授權 → 偵測裝置 → 開始唯讀監測"))
}

func (u *Window) overviewRows() []layout.Widget {
	rows := []layout.Widget{u.actions(u.iconPrimary(&u.scan, iconRefresh, "偵測裝置"), u.help("overview", "最多四台；選取只切換查看，監測不授權停止 App 或停用商店。"))}
	if len(u.snapshot.Devices) == 0 {
		rows = append(rows, u.connectionHelp())
	}
	if u.deviceButtons == nil {
		u.deviceButtons = map[string]*widget.Clickable{}
	}
	if u.monitorButtons == nil {
		u.monitorButtons = map[string]*widget.Clickable{}
	}
	for i := 0; i < len(u.snapshot.Devices); i += 2 {
		cards := []layout.Widget{u.deviceCard(u.snapshot.Devices[i])}
		if i+1 < len(u.snapshot.Devices) {
			cards = append(cards, u.deviceCard(u.snapshot.Devices[i+1]))
		}
		rows = append(rows, u.columns(cards...))
	}
	if len(u.snapshot.Settings.Devices) > 0 {
		rows = append(rows, u.helpHeading("remember-monitor", "記憶的唯讀監測", "核對身分後只恢復唯讀；睡眠或變更參數後須手動重開監測，不恢復操作授權。"))
		if u.forgetButtons == nil {
			u.forgetButtons = map[string]*widget.Clickable{}
		}
		for _, key := range u.snapshot.Settings.Devices {
			if u.forgetButtons[key] == nil {
				u.forgetButtons[key] = &widget.Clickable{}
			}
			rows = append(rows, u.fields(u.text(key), u.iconButton(u.forgetButtons[key], iconDelete, "移除記憶並停止監測："+key)))
		}
	}
	return rows
}

func (u *Window) deviceCard(v application.View) layout.Widget {
	if u.deviceButtons[v.Serial] == nil {
		u.deviceButtons[v.Serial] = &widget.Clickable{}
	}
	if u.monitorButtons[v.Serial] == nil {
		u.monitorButtons[v.Serial] = &widget.Clickable{}
	}
	monitor := "開始唯讀監測"
	if v.Selected {
		monitor = "停止監測及授權"
	}
	available, total, at := "尚無資料", "尚無資料", "尚未完成採樣"
	if !v.At.IsZero() {
		available, total, at = optionalMiB(v.Overview.Available), mib(v.Overview.Total), "最後完成 "+v.At.Local().Format("15:04:05")
	}
	mode := modeLabel(v.AutomationMode)
	status := statusParts(statusLabel(v.State), mode)
	if v.Selected {
		status += " · 監測中"
	} else {
		status += " · 未監測"
	}
	details := []layout.Widget{
		u.choice(u.deviceButtons[v.Serial], abbreviated(v.Model, 28)+" · "+v.Serial, v.Serial == u.selected),
		u.note(fmt.Sprintf("使用者 %d · %s", v.Identity.User, status)),
		u.metric("可用記憶體", available, "總量 "+total+" · "+at),
		u.note(freshness(time.Now(), v.Started, time.Duration(u.snapshot.Settings.OverviewSeconds)*time.Second, v.Selected, v.Error == "")),
	}
	if v.Error != "" {
		details = append(details, u.text(v.Error))
	}
	if v.AliasOf != "" {
		details = append(details, u.note("同一手機的另一連線 → "+v.AliasOf))
	}
	protected := u.snapshot.Settings.Protected[scope(v)]
	details = append(details, u.note(fmt.Sprintf("追蹤 %d 個 App · 保護 %d 個遊戲", len(v.Apps), len(protected))))
	for _, g := range u.snapshot.Games {
		if g.Device == v.Identity.ID && g.User == v.Identity.User && g.Current != nil {
			details = append(details, u.text("遊戲："+g.Current.Package+" · "+g.Current.Status))
		}
	}
	if u.deviceDetailButtons == nil {
		u.deviceDetailButtons = map[string]*widget.Clickable{}
	}
	if u.deviceDetailButtons[v.Serial] == nil {
		u.deviceDetailButtons[v.Serial] = &widget.Clickable{}
	}
	monitorIcon := iconObserve
	if v.Selected {
		monitorIcon = iconStop
	}
	details = append(details, u.actions(u.iconAction(u.monitorButtons[v.Serial], monitorIcon, monitor, monitor, !v.Selected, false), u.button(u.deviceDetailButtons[v.Serial], "採樣明細")))
	return u.card(details...)
}

func (u *Window) analysisRows(v application.View) []layout.Widget {
	return u.installedRows(v)
}

func memoryValue(v application.View) string {
	if v.At.IsZero() {
		return "尚無資料"
	}
	return optionalMiB(v.Overview.Available)
}

func (u *Window) trackingRows(v application.View) []layout.Widget {
	rows := []layout.Widget{
		u.helpHeading("history-query", "歷史比較", "最多八個 App；套件留白查裝置 RAM。選好項目後查詢，只讀本機紀錄。"),
		u.columns(u.appSelectionField(&u.appPicker, comparisonPackages(u.historyPackages.Text())), u.editor(&u.historyRange, "時間範圍", "1m～720h，例如 24h")),
		u.actions(u.tabChoice(&u.historyPresets[0], "1 小時", u.historyRange.Text() == "1h"), u.tabChoice(&u.historyPresets[1], "6 小時", u.historyRange.Text() == "6h"), u.tabChoice(&u.historyPresets[2], "24 小時", u.historyRange.Text() == "24h"), u.tabChoice(&u.historyPresets[3], "7 天", u.historyRange.Text() == "168h"), u.iconPrimary(&u.history, iconSearch, "查詢歷史比較")),
	}
	if plot := u.historyRows(v); len(plot) > 0 {
		rows = append(rows, plot...)
	} else {
		rows = append(rows, u.note("尚未載入歷史，請選擇範圍後查詢。"))
	}
	trackIcon, trackDescription := iconAdd, "加入手動追蹤"
	if containsPackage(u.snapshot.Settings.Tracked[scope(v)], u.packageEditor.Text()) {
		trackIcon, trackDescription = iconRemove, "移除手動追蹤；規則或保護依賴仍可能採樣"
	}
	rows = append(rows, u.helpHeading("tracking", "手動追蹤", fmt.Sprintf("每 %d 秒採樣；未執行或權限不足保留缺值，規則與保護依賴仍會採樣。", u.snapshot.Settings.AppSeconds)), u.fields(u.appSelectionField(&u.pickerTracking, comparisonPackages(u.packageEditor.Text())), u.iconButton(&u.track, trackIcon, trackDescription)))
	for _, r := range v.Apps {
		value := "缺值"
		if r.PSS != nil {
			value = mib(*r.PSS)
		}
		rows = append(rows, u.columns(u.stack(u.text(u.nameChoice(v, r.Package).Text), u.note(r.Package)), u.numeric(value), u.stack(u.note(statusParts(statusLabel(r.Status), r.Detail)), u.note(freshness(time.Now(), r.Started, time.Duration(u.snapshot.Settings.AppSeconds)*time.Second, v.Selected, r.Status == "valid" && r.PSS != nil)))))
	}
	rows = append(rows, u.heading("其他操作"), u.actions(u.button(&u.advanced[0], "名稱、別名與手動停止"), u.button(&u.advanced[1], "選用 root 唯讀補充")))
	return rows
}

func disclosure(open bool, s string) string {
	if open {
		return "收合 · " + s
	}
	return "展開 · " + s
}
func modeLabel(mode string) string {
	switch mode {
	case "armed":
		return "已啟用自動停止"
	case "observe":
		return "只觀察"
	case "disabled":
		return "規則停用"
	}
	return "尚未核對規則狀態"
}

func (u *Window) ruleRows(v application.View) []layout.Widget {
	rows := []layout.Widget{u.actions(u.tabChoice(&u.ruleTabs[0], "規則設定", u.ruleTab == 0), u.tabChoice(&u.ruleTabs[1], "稽核事件", u.ruleTab == 1))}
	if u.ruleTab == 1 {
		return append(rows, u.eventRows()...)
	}
	rules, p := u.snapshot.Settings.Rules[scope(v)], u.snapshot.Settings.Safety
	rows = append(rows, u.section(u.helpHeading("rule-mode", modeLabel(v.AutomationMode), "預設只觀察；變更規則、重開或重連均須重新授權停止。"), u.text(v.AutomationReason), u.actions(u.tabChoice(&u.ruleDisabled, "停用判斷", v.AutomationMode == "disabled"), u.tabChoice(&u.ruleObserve, "只觀察", v.AutomationMode == "observe"))),
		u.heading("允許清單與門檻"), u.columns(u.fields(u.appSelectionField(&u.appPicker, comparisonPackages(u.rulePackage.Text())), u.iconButton(&u.ruleAllow, iconProtect, "加入／移除允許，回到觀察")), u.fields(u.editor(&u.threshold, "PSS 門檻 MiB", "0 移除；例如 512"), u.iconButton(&u.ruleThreshold, iconSave, "保存門檻，回到觀察"))))
	allowed := append([]string(nil), rules.Allowed...)
	sort.Strings(allowed)
	if len(allowed) == 0 {
		rows = append(rows, u.note("允許清單空白，不會自動停止。"))
	}
	for _, pkg := range allowed {
		rows = append(rows, u.columns(u.text(pkg), u.numeric("允許 · 門檻 "+optionalThreshold(rules.Thresholds, pkg))))
	}
	thresholds := make([]string, 0, len(rules.Thresholds))
	for pkg := range rules.Thresholds {
		thresholds = append(thresholds, pkg)
	}
	sort.Strings(thresholds)
	for _, pkg := range thresholds {
		if !containsPackage(allowed, pkg) {
			rows = append(rows, u.columns(u.text(pkg), u.numeric("未在允許清單 · "+mib(rules.Thresholds[pkg]))))
		}
	}
	protected := u.snapshot.Settings.Protected[scope(v)]
	for _, pkg := range protected {
		rows = append(rows, u.note("保護優先，不自動停止："+pkg))
	}
	rows = append(rows, u.helpHeading("rule-limits", "低 RAM 與限制", "僅停止安全背景 App；排除前景未知、共用 UID、系統元件與受保護遊戲。"), u.card(u.text(fmt.Sprintf("低 RAM：%s · 觸發 %d%%／恢復 %d%%\n持續 %d 秒／%d 筆 · 冷卻 %d 秒\n裝置間隔 %d 秒 · 每 %d 秒最多 %d 次", boolLabel(rules.Low), p.LowPercent, p.RecoverPercent, p.SustainSeconds, p.MinSamples, p.CooldownSeconds, p.IntervalSeconds, p.WindowSeconds, p.MaxAttempts)), u.iconButton(&u.ruleLow, iconRefresh, "切換低 RAM 規則，回到觀察")), u.heading("本次連線授權"), u.text("停止 App 可能中斷通知、下載、播放或遺失未儲存資料；會先開啟當次確認對話框。"), u.safety(&u.ruleArmed, iconWarning, "啟用自動停止", "依目前允許清單啟用本次連線"))
	return rows
}

func optionalThreshold(values map[string]int64, pkg string) string {
	if n, ok := values[pkg]; ok {
		return mib(n)
	}
	return "未設定"
}
func containsPackage(values []string, pkg string) bool {
	for _, v := range values {
		if v == pkg {
			return true
		}
	}
	return false
}

func (u *Window) gameRows(v application.View) []layout.Widget {
	rows := u.recoveryRows()
	rows = append(rows, u.helpHeading("game-protect", "選擇遊戲", "開始僅建立觀察工作階段，不啟動遊戲或自動停用商店。保護僅防本工具誤停，不保證保活。"), u.fields(u.appSelectionField(&u.appPicker, comparisonPackages(u.gamePackage.Text())), u.actions(u.iconPrimary(&u.gameStart, iconProtect, "開始並保護遊戲"), u.iconButton(&u.protect, iconProtect, "加入／移除保護"))))
	for _, pkg := range u.snapshot.Settings.Protected[scope(v)] {
		rows = append(rows, u.note("已保護："+pkg))
	}
	rows = append(rows, u.heading("觀察與標記事件"))
	active := false
	for _, g := range u.snapshot.Games {
		if g.Device != v.Identity.ID || g.User != v.Identity.User {
			continue
		}
		if c := g.Current; c != nil {
			active = true
			rows = append(rows, u.card(u.text(statusParts(c.Package, statusLabel(c.Status))), u.note("開始 "+c.Started.Local().Format("01-02 15:04:05"))))
			for i := len(c.Markers) - 1; i >= 0 && i >= len(c.Markers)-100; i-- {
				m := c.Markers[i]
				rows = append(rows, u.note(statusParts(m.At.Local().Format("15:04:05"), statusLabel(m.Kind), m.Detail)))
			}
		}
		pkgs := make([]string, 0, len(g.Blocks))
		for pkg := range g.Blocks {
			pkgs = append(pkgs, pkg)
		}
		sort.Strings(pkgs)
		for _, pkg := range pkgs {
			rows = append(rows, u.text("商店阻擋已停用："+pkg+" · "+g.Blocks[pkg].Reason))
		}
	}
	if !active {
		rows = append(rows, u.note("目前沒有進行中的遊戲工作階段。"))
	}
	rows = append(rows,
		u.actionBar("game-markers", []barAction{{button: &u.rewardFailed, icon: iconWarning, label: "領獎異常", danger: true}}, []barAction{{button: &u.gameAd, icon: iconFlag, label: "標記：剛看廣告"}, {button: &u.gameRestart, icon: iconRefresh, label: "標記：遊戲重載"}, {button: &u.rewardOK, icon: iconDone, label: "標記：正常領獎"}, {button: &u.gameExits, icon: iconHistory, label: "查遊戲退出原因"}}),
		u.helpRow("game-markers", "人工標記僅供比對，不證明重啟原因。", "不保證補發獎勵；短暫切換可能漏記。"),
		u.heading("結束與復原"), u.safety(&u.gameEnd, iconRestore, "結束並嘗試還原", "嘗試還原遊戲連動的商店，保留保護名單"),
		u.helpHeading("store-risk", "遊戲連動 · 暫停商店", "另須確認；影響此使用者所有 App 的更新、內購、授權及領獎，不動 Play 服務。手動停用的項目不會由遊戲接管。"), u.text("可能影響商店與領獎；斷線或當機不保證復原。"), u.safety(&u.prepareStore, iconWarning, "準備暫停商店", "核對狀態並取得當次確認，尚不停用"), u.button(&u.advanced[2], "遊戲前準備與限制重設"))
	return rows
}

func (u *Window) recoveryRows() []layout.Widget {
	return u.recoveryRowsFor(application.View{}, false)
}

func (u *Window) recoveryRowsFor(v application.View, filter bool) []layout.Widget {
	var rows []layout.Widget
	if len(u.snapshot.Pending) > 0 {
		rows = append(rows, u.helpHeading("store-operations", "商店操作紀錄", "遊戲來源會在停止連動時嘗試復原；手動停用只由你手動啟用。未知或未完成項目仍須逐筆核對。"))
	}
	if u.restoreButtons == nil {
		u.restoreButtons = map[string]*widget.Clickable{}
		u.exportButtons = map[string]*widget.Clickable{}
	}
	for _, p := range u.snapshot.Pending {
		if filter && (p.Device != v.Identity.ID || p.User != v.Identity.User) {
			continue
		}
		if u.exportButtons[p.ID] == nil {
			u.exportButtons[p.ID] = &widget.Clickable{}
		}
		origin := "來源未確認"
		if p.Independent() {
			origin = "手動停用；僅手動啟用"
		} else if p.GameLinked() {
			origin = "遊戲連動：" + p.Game
		}
		label := "核對手動啟用"
		if p.GameLinked() {
			label = "核對遊戲復原"
		}
		detail := statusParts(origin, statusLabel(p.Status))
		if p.RequiresRecovery() {
			detail += "\n待處理：請核對原始狀態"
		}
		if p.Action == "enable" {
			label = "核對啟用結果"
			detail = statusParts("明確啟用商店", statusLabel(p.Status))
		}
		changed := v.Store != nil && p.Device == v.Identity.ID && p.User == v.Identity.User && p.Install != v.Store.Install
		if changed {
			label = "核對安裝變更"
			detail += "\n安裝已變更：先確認結束舊責任，不套用舊原值。"
		}
		actions := []layout.Widget{}
		if !filter || p.RequiresRecovery() && !changed {
			if u.restoreButtons[p.ID] == nil {
				u.restoreButtons[p.ID] = &widget.Clickable{}
			}
			actions = append(actions, u.safety(u.restoreButtons[p.ID], iconRestore, label, "核對原始狀態；仍須固定目標確認"))
		}
		actions = append(actions, u.iconButton(u.exportButtons[p.ID], iconExport, "另存純文字復原摘要"))
		rows = append(rows, u.card(u.text(fmt.Sprintf("裝置 %s · 使用者 %d\n%s", p.Device, p.User, detail)), u.actions(actions...)))
	}
	if u.snapshot.DatabaseError != "" {
		rows = append(rows, u.text("僅採可信獨立紀錄，原資料庫不覆寫；仍須逐筆確認。"), u.safety(&u.independentRecovery, iconRestore, "改用獨立復原紀錄", "重查獨立紀錄，尚不復原"))
	}
	return rows
}

func (u *Window) settingsRows(v application.View) []layout.Widget {
	rows := u.toolRootRows()
	adb := u.section(
		u.helpHeading("adb-tool", "ADB 工具", "偵測依目前欄位檢查檔案及版本，不保存或切換工具。不論有無工具均可下載：先查 Google 官方最新穩定版，確認來源、校驗、目錄與條款後才下載；不背景更新或覆寫舊工具。"),
		u.editor(&u.adb, "ADB 路徑", `C:\platform-tools\adb.exe`),
		u.actionBar("adb", []barAction{{button: &u.saveADB, icon: iconSave, label: "驗證並保存 ADB", primary: true}}, []barAction{{button: &u.pickADB, icon: iconFolder, label: "選取 adb.exe"}, {button: &u.checkADB, icon: iconRefresh, label: "偵測工具狀態", enabled: func() bool { return u.snapshot.ToolChecks["adb"].Status != "running" }}}), u.actions(u.toolDownloadButton("adb")), u.toolCheckStatus("adb"), u.toolProgress("adb"))
	rows = append(rows, adb, u.note("名稱與圖示改由離線 HTML 匯入；Google Play 僅在同意後補查缺名項目。"), u.button(&u.importOpen, "匯入名稱與圖示"))
	return rows
}

func (u *Window) privacyRows() []layout.Widget {
	rows := u.themeRows()
	rows = append(rows, u.helpHeading("play-privacy", "Play 名稱與隱私", "手動查詢會傳送套件 ID 給 Google。另開啟自動補查後，會逐項傳送仍缺名且目前可歸屬 PSS 大於 0 的 App ID，不限畫面可見項目；不傳 HTML 或圖示。已送請求無法收回，撤回停止新查詢，快取可另清除，與商店停用無關。"))
	consent := "同意傳送單一套件名稱給 Google"
	if u.snapshot.Settings.PlayConsent {
		consent = "撤回 Play 名稱查詢同意"
	}
	auto := "開啟有用量且缺名 App 的自動補查"
	if u.snapshot.Settings.AutoPlayNames {
		auto = "關閉 Play 自動補查"
	}
	return append(rows, u.actionBar("privacy", []barAction{{button: &u.playConsent, icon: iconWeb, label: consent}, {button: &u.autoPlay, icon: iconObserve, label: auto}}, []barAction{{button: &u.clearPlay, icon: iconDelete, label: "清除 Play 名稱快取"}}), u.helpRow("retention", fmt.Sprintf("歷史目標：%d 天／%s", u.snapshot.Settings.RetentionDays, mib(u.snapshot.Settings.HistoryBytes)), "容量不是硬配額；必要稽核與未結案復原不刪，用量與位置見本機診斷。"))
}

func (u *Window) connectionRows() []layout.Widget {
	label := "連線"
	if strings.TrimSpace(u.pairing.Text()) != "" {
		label = "配對"
	}
	rows := u.activeADBRows()
	rows = append(rows,
		u.helpHeading("wifi", "Wi-Fi 連線與配對", "配對埠與連線埠通常不同；不掃網段，配對碼不保存。"), u.text("僅限可信任私人網路。"),
		u.columns(u.editor(&u.endpoint, "IP:PORT", "192.168.1.2:37000"), u.editor(&u.pairing, "六位配對碼 · 留白則連線", "123456")),
		u.actions(u.iconAction(&u.connect, iconWiFi, label, "配對碼留白時連線，有碼時配對；只在點擊後送出", true, false)),
		u.helpRow("pairing-next", "配對後的連線方式", "配對成功後清除配對碼，請改填手機顯示的連線埠再按連線，不會自動連到配對埠。"))
	rows = append(rows, u.endpointRows()...)
	rows = append(rows, u.discoveryRows()...)
	return append(rows, u.helpHeading("tcpip", "Android 8～10 · USB 轉 TCP/IP", "先 USB 授權並開始監測；下一步獨立確認，未知結果不重送。"), u.text("可能未加密並重啟連線，禁止公共網路。"), u.fields(u.editor(&u.wirelessPort, "TCP/IP 埠", "預設 5555"), u.safety(&u.wirelessPrepare, iconWiFi, "準備切換 TCP/IP", "核對 USB 裝置，進入確認")))
}

func comparisonPackages(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" && !containsPackage(out, p) {
			out = append(out, p)
		}
	}
	return out
}
