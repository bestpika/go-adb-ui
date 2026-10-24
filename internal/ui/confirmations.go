package ui

import (
	"fmt"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/catalog"
)

// Only one fixed-target confirmation is interactive. The global safety header
// stays outside this panel, including while the risk text is scrolled.
func (u *Window) confirmationKey() string {
	if c := u.snapshot.RebuildConfirmation; c != nil {
		return "rebuild/" + c.Token
	}
	if c := u.snapshot.TabConfirmation; c != nil {
		return "tab/" + c.Token
	}
	if c := u.snapshot.StopConfirmation; c != nil {
		return "stop/" + c.Token
	}
	if c := u.snapshot.StoreConfirmation; c != nil {
		return "store/" + c.Token
	}
	if c := u.snapshot.WirelessConfirmation; c != nil {
		return "wireless/" + c.Token
	}
	if c := u.snapshot.ToolConfirmation; c != nil {
		return "tool/" + c.Token
	}
	if c := u.snapshot.Features.Confirmation; c != nil {
		return "feature/" + c.Token
	}
	return ""
}

func (u *Window) confirmationActions() (cancel, confirm *widget.Clickable, command application.Command) {
	if c := u.snapshot.RebuildConfirmation; c != nil {
		return &u.cancelRebuild, &u.confirmRebuild, application.Command{Kind: "confirm-rebuild", Text: c.Token, Confirmed: true}
	}
	if c := u.snapshot.TabConfirmation; c != nil {
		return &u.cancelTab, &u.confirmTab, application.Command{Kind: "confirm-tab-close", Text: c.Token, Confirmed: true}
	}
	if c := u.snapshot.StopConfirmation; c != nil {
		return &u.cancelStop, &u.confirmStop, application.Command{Kind: "confirm-stop", Text: c.Token, Confirmed: true, AllowForeground: c.Foreground, AllowProtected: c.Protected}
	}
	if c := u.snapshot.StoreConfirmation; c != nil {
		return &u.cancelStore, &u.confirmStore, application.Command{Kind: "confirm-store", Text: c.Token, Confirmed: true}
	}
	if c := u.snapshot.WirelessConfirmation; c != nil {
		return &u.wirelessCancel, &u.wirelessConfirm, application.Command{Kind: "confirm-wireless", Text: c.Token, Confirmed: true}
	}
	if c := u.snapshot.ToolConfirmation; c != nil {
		return &u.toolCancel, &u.toolConfirm, application.Command{Kind: "confirm-tool", Text: c.Token, Confirmed: true}
	}
	if c := u.snapshot.Features.Confirmation; c != nil {
		choices := map[string]bool{}
		for _, v := range u.featureChoices {
			if v.Value != "" {
				choices[v.Value] = true
			}
		}
		return &u.featureCancel, &u.featureConfirm, application.Command{Kind: "confirm-feature", Text: c.Token, Confirmed: true, Choices: choices}
	}
	return nil, nil, application.Command{}
}

func (u *Window) updateConfirmation(gtx layout.Context) {
	for u.modalOutside.Clicked(gtx) {
	}
	for u.modalSurface.Clicked(gtx) {
	}
	id := u.confirmationKey()
	if id == "" {
		if u.confirmationSent != "" && u.importExpanded {
			u.importExpanded, u.importWaiting = false, false
			u.modalReturnFocus = u.importReturn
		}
		if u.focusedConfirmation != "" && u.returnFocus != nil {
			gtx.Execute(key.FocusCmd{Tag: u.returnFocus})
		}
		u.focusedConfirmation, u.confirmationSent = "", ""
		u.confirmGesture.reset()
		return
	}
	cancel, confirm, command := u.confirmationActions()
	u.confirmGesture.observe(u.confirmationTargetKey() + fmt.Sprintf("/%#v", command))
	if id != u.focusedConfirmation {
		u.returnFocus = u.confirmationReturn
		if u.returnFocus == nil {
			u.returnFocus = &u.homeButton
		}
		u.confirmationReturn = nil
		u.featureChoices = map[string]*widget.Enum{}
		u.focusedConfirmation, u.confirmationSent = id, ""
		u.confirmList.Position = layout.Position{}
		u.confirmGesture.reset()
		for confirm.Clicked(gtx) {
		}
		gtx.Execute(key.FocusCmd{Tag: cancel})
	}
	if cancel.Clicked(gtx) {
		u.cancelConfirmations()
		return
	}
	if u.snapshot.ToolConfirmation != nil && u.toolLicense.Clicked(gtx) {
		if err := openToolLicense(); err != nil {
			u.localMessage = "無法開啟瀏覽器，請手動開啟 https://developer.android.com/studio/terms"
		}
	}
	if u.importExpanded && u.importBack.Clicked(gtx) && u.snapshot.Features.Confirmation != nil && u.snapshot.Features.Confirmation.Kind == "name-import" {
		u.send(application.Command{Kind: "cancel-feature"})
		u.importWaiting = false
		u.importFocusPending = true
		u.confirmGesture.reset()
		return
	}
	for confirm.Clicked(gtx) {
		if u.confirmationSent == id || !u.confirmationAllowed() {
			u.confirmGesture.reset()
			continue
		}
		_, _, command = u.confirmationActions()
		if !u.confirmGesture.accept(gtx.Now, u.confirmationTargetKey()+fmt.Sprintf("/%#v", command)) {
			continue
		}
		if u.send(command) {
			u.confirmationSent = id
			if c := u.snapshot.ToolConfirmation; c != nil && command.Kind == "confirm-tool" {
				u.toolDraftToken, u.toolDraftKind, u.toolDraftText = c.Token, c.Kind, u.toolEditor(c.Kind).Text()
			}
		}
	}
}

func (u *Window) confirmationTargetKey() string {
	if c := u.snapshot.Features.Confirmation; c != nil {
		copy := *c
		copy.ImportPreview = nil // The immutable token owns the bounded image payload.
		return fmt.Sprintf("%s/%#v", u.confirmationKey(), copy)
	}
	return fmt.Sprintf("%s/%#v/%#v/%#v/%#v/%#v/%#v", u.confirmationKey(), u.snapshot.RebuildConfirmation, u.snapshot.TabConfirmation, u.snapshot.StopConfirmation, u.snapshot.StoreConfirmation, u.snapshot.WirelessConfirmation, u.snapshot.ToolConfirmation)
}

func (u *Window) confirmationRows() []layout.Widget {
	if u.snapshot.RebuildConfirmation != nil {
		return []layout.Widget{u.heading("清空並重建資料庫？"), u.text("會清除資料庫與附檔，全部歷史、外部開啟紀錄、App 名稱帳本及尚未同步的跨手機別名重新開始，不保留備份，無法復原。"), u.text("設定、PAT 保護密文、商店及一般 App 的獨立原值證據不變，不會因此啟用手機上的 App。完成後請重新啟動程式；功能不因重建鎖定，操作仍須重新取得當次授權。")}
	}
	if c := u.snapshot.TabConfirmation; c != nil {
		text := "USB 只停止本工具工作，不代表已拔除 USB 或關閉手機偵錯。"
		if c.Target != "" {
			text = "將真正中斷 Wi-Fi ADB 連線 " + c.Target + "\n公告／數字端點 " + c.Endpoint + "，也會影響共用 ADB 的其他程式。不取消手機配對、不重啟 server、不切斷其他端點。"
		}
		if c.Offline {
			text = "ADB 已回報此連線不在清單；會再次核對，無待復原責任才關閉。沒有送出全域斷線，也不取消配對。"
		}
		return []layout.Widget{u.heading("是否中斷連線並關閉標籤？"), u.text(fmt.Sprintf("裝置 %s\n使用者 %d · 連線 %s\n有效至 %s", c.Serial, c.Identity.User, c.Identity.Session, c.Expires.Local().Format("15:04:05"))), u.text("先停止此裝置工作並撤銷授權，安全結束遊戲及核對必要商店復原。復原或中斷失敗會保留標籤及錯誤，不讓工作在背景繼續。"), u.text(text)}
	}
	if c := u.snapshot.StopConfirmation; c != nil {
		rows := []layout.Widget{u.heading("確認停止 App"), u.text(fmt.Sprintf("%s\n完整套件 %s\n裝置 %s · 使用者 %d\n連線 %s\n有效至 %s", c.Name, c.Package, c.Serial, c.User, c.Session, c.Expires.Local().Format("15:04:05"))), u.text("可能中斷通知、下載、播放及遺失未儲存資料。目標已固定，切換頁面不會改變對象。Esc 可取消；送出前仍會重新核對。")}
		if c.Foreground {
			rows = append(rows, u.text("額外風險：這是前景 App。雙擊確定代表本次仍要停止，可能立即中斷正在操作的畫面。"))
		}
		if c.Protected {
			rows = append(rows, u.text("額外風險：這是受保護遊戲。雙擊確定僅允許本次停止，不刪除保護名單，也不授權自動停止。"))
		}
		return rows
	}
	if c := u.snapshot.StoreConfirmation; c != nil {
		origin := "遊戲連動：" + c.Game
		restore := "正常結束遊戲時會嘗試精確還原。"
		consent := "我了解風險，同意本次遊戲暫停商店與正常結束時精確還原"
		if c.Independent {
			origin = "手動商店控制，不綁定遊戲"
			restore = "此手動停用僅在主動啟用並確認後恢復原值；遊戲停止、RAM 監測啟停、正常關閉標籤或程式都不會啟用。"
			consent = "我了解風險，同意本次手動停用，之後需手動啟用"
		}
		rows := []layout.Widget{u.heading("確認固定商店操作"), u.text(fmt.Sprintf("裝置 %s · 使用者 %d\n%s\n固定套件 com.android.vending\n原始 enabled=%d · 有效至 %s", c.Serial, c.User, origin, c.Original, c.Expires.Local().Format("15:04:05")))}
		if c.ResolveInstall {
			rows = append(rows, u.text(c.InstallChange), u.text("本次只以兩次唯讀核對確認目前安裝，將舊紀錄結案並保留原值與證據。不啟用、不停用、不還原，也不宣稱已恢復舊狀態。結案後請依目前商店狀態重新確認啟停；遊戲來源的這筆舊紀錄也不再自動還原。雙擊確定表示你已核對上述變更，同意結束舊責任。"))
		} else if c.EnableCheck {
			rows = append(rows, u.text("僅兩次唯讀核對上次商店啟用結果，不重送。若尚未啟用則結案，必須重新確認才可再試；不覆寫外部變更。"))
		} else if c.Enable && c.Operation == "" {
			rows = append(rows, u.text("沒有本工具停用前原值。本次明確設為啟用 enabled=1，不宣稱恢復原值；只處理 Google Play 商店，不動 Play 服務、不清資料。結果未知不重送，保留紀錄供唯讀核對。"))
		} else if c.Operation == "" {
			if c.PreviousOperation != "" {
				rows = append(rows, u.text("手機已手動啟用商店。本次確認先以兩次唯讀核對結束舊停用紀錄，再依上列目前原值建立新的停用紀錄並停用。舊原始證據保留；核對或保存失敗就不再次停用。"))
			}
			rows = append(rows, u.text("暫停會影響此使用者所有 App 的商店、更新、內購、授權及廣告領獎，也可能改跳瀏覽器。不能保證阻擋跳轉、保活或補發獎勵。不解除安裝更新、不清資料、不停用 Google Play 服務。\n"+restore+"斷線、當機或電腦關機時無法遠端啟用，需要重新連線核對。正常領獎優先：遊戲連動異常會嘗試復原，手動停用則請先手動啟用。"), u.text("雙擊確定表示："+consent))
		} else if c.CheckEnabled {
			rows = append(rows, u.text(fmt.Sprintf("手機目前 enabled=%d。本次只以兩次唯讀核對結束舊手動停用紀錄，不送出啟用、停用或還原指令。若啟用值不同於原值，記為外部啟用結案，不冒稱精確還原。狀態或安裝身分改變時不結案。", c.ObservedEnabled)))
		} else {
			rows = append(rows, u.text("只核對並還原上列原始值，不再次停用商店。外部變更或安裝身分不符時不覆寫；讀回原值才能結案。"))
		}
		return rows
	}
	if c := u.snapshot.WirelessConfirmation; c != nil {
		return []layout.Widget{u.heading("確認 USB 轉 TCP/IP"), u.text(fmt.Sprintf("裝置 %s · 使用者 %d\n連線 %s · 埠 %d\n有效至 %s", c.Serial, c.User, c.Session, c.Port, c.Expires.Local().Format("15:04:05"))), u.text("Android 8～10 的 TCP/IP 偵錯不是 Android 11 無線配對，內容可能未加密，僅限可信任私人網路。切換會重啟偵錯連線並撤銷本工具授權，不保證成功。\n結果未知不重送；請重新掃描並手動輸入手機 IP:埠。使用後關閉手機偵錯或重新開機。雙擊確定只同意本次切換。")}
	}
	if c := u.snapshot.ToolConfirmation; c != nil {
		algorithm, checksum := "SHA-256", c.SHA256
		if c.Spec.Algorithm != "" {
			algorithm, checksum = c.Spec.Algorithm, c.Spec.Checksum
		}
		return []layout.Widget{
			u.heading("確認下載官方工具"),
			u.text(fmt.Sprintf("工具 %s\n當次固定版本 %s\n來源 %s\n%s %s\n保存目錄 %s\n目前路徑 %s\n有效至 %s", c.Name, c.Version, c.URL, algorithm, checksum, c.Directory, c.PreviousPath, c.Expires.Local().Format("15:04:05"))),
			u.text("僅下載 Windows 官方封裝。同來源校驗不是獨立簽章，SHA-1 與 SHA-256 強度不同。核對完整性、解壓縮並執行 version 後才保存路徑；不啟動 ADB server、不連接手機、不改 PATH、不覆寫舊工具、不安裝驅動程式。\n若目前路徑已改，或更換 ADB 時仍有遊戲／待復原，只保留檔案不切換。啟用新 ADB 會停止監測及撤權，須重新選取監測。\n版本查詢及下載會連線至 Google，讓來源得知 IP 等一般連線資訊，不傳送裝置或 App 清單。可取消，不背景自動更新。\nGoogle 工具條款：" + c.LicenseURL + "\n保留官方 NOTICE 與全部授權，請遵守相關條款。"),
			u.iconAction(&u.toolLicense, iconWeb, "開啟官方工具條款", "以預設瀏覽器開啟 Google 官方工具條款", false, false),
			u.text("雙擊確定表示同意上列條款與本次下載、驗證後保存路徑；取消不下載。"),
		}
	}
	if c := u.snapshot.Features.Confirmation; c != nil {
		rows := []layout.Widget{u.heading(c.Title), u.text("有效至 " + c.Expires.Local().Format("15:04:05"))}
		for _, line := range c.Lines {
			rows = append(rows, u.text(line))
		}
		for _, entry := range c.ImportPreview {
			name := entry.Name
			if name == "" {
				name = "缺名，保留圖示"
			}
			preview := application.View{Names: map[string]appname.Name{entry.Package: {Icon: entry.Icon, At: c.Expires}}}
			rows = append(rows, u.appIdentity(preview, entry.Package, name))
		}
		for _, conflict := range c.Conflicts {
			choice := u.featureChoices[conflict.ID]
			if choice == nil {
				choice = &widget.Enum{}
				u.featureChoices[conflict.ID] = choice
			}
			rows = append(rows, u.text(fmt.Sprintf("自訂名稱衝突 %s", conflict.ID)), material.RadioButton(u.theme, choice, "", "保留本機："+conflict.Local).Layout)
			for _, value := range catalog.ConflictOptions(conflict) {
				label := value
				if label == "" {
					label = "清除自訂名稱"
				}
				rows = append(rows, material.RadioButton(u.theme, choice, catalog.ConflictKey(conflict, value), "採用 GitHub："+label).Layout)
			}
		}
		return rows
	}
	return nil
}

func (u *Window) confirmationPanel(gtx layout.Context) layout.Dimensions {
	cancel, confirm, _ := u.confirmationActions()
	rows := u.confirmationRows()
	title := rows[0]
	rows = rows[1:]
	if u.localMessage != "" {
		rows = append([]layout.Widget{u.text(u.localMessage)}, rows...)
	}
	return u.dialogFrame(gtx, title,
		func(gtx layout.Context) layout.Dimensions {
			return material.List(u.theme, &u.confirmList).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Top: 8, Bottom: 8, Right: 12}.Layout(gtx, rows[i])
			})
		},
		u.actions(func(gtx layout.Context) layout.Dimensions {
			if !u.importExpanded || u.snapshot.Features.Confirmation == nil || u.snapshot.Features.Confirmation.Kind != "name-import" {
				return layout.Dimensions{}
			}
			return u.button(&u.importBack, "返回來源")(gtx)
		}, u.iconAction(cancel, iconBack, "取消", "取消，返回程式；Esc 亦可取消", false, false), func(gtx layout.Context) layout.Dimensions {
			if u.confirmationSent == u.confirmationKey() {
				return u.note("已送出，等待核對結果；不重複送出")(gtx)
			}
			if !u.confirmationAllowed() {
				gtx = gtx.Disabled()
			}
			label := "雙擊確定"
			if !u.confirmGesture.first.IsZero() && gtx.Now.Sub(u.confirmGesture.first) <= confirmInterval {
				label = "請再點一下確定"
				gtx.Execute(op.InvalidateCmd{At: u.confirmGesture.first.Add(confirmInterval + time.Millisecond)})
			}
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(190), gtx.Dp(190)
			return u.safety(confirm, iconWarning, label, "500 毫秒內連續兩次確定才執行；取消及 Esc 只需一次")(gtx)
		}))
}

func (u *Window) confirmationAllowed() bool {
	if c := u.snapshot.RebuildConfirmation; c != nil {
		return c.Token != "" && time.Now().Before(c.Expires)
	}
	if c := u.snapshot.TabConfirmation; c != nil {
		return c.Token != "" && time.Now().Before(c.Expires)
	}
	if c := u.snapshot.StopConfirmation; c != nil {
		return c.Token != "" && time.Now().Before(c.Expires)
	}
	if c := u.snapshot.StoreConfirmation; c != nil {
		return c.Token != "" && time.Now().Before(c.Expires)
	}
	if c := u.snapshot.WirelessConfirmation; c != nil {
		return c.Token != "" && time.Now().Before(c.Expires)
	}
	if c := u.snapshot.ToolConfirmation; c != nil {
		return c.Token != "" && time.Now().Before(c.Expires)
	}
	if c := u.snapshot.Features.Confirmation; c != nil {
		return c.Token != "" && time.Now().Before(c.Expires)
	}
	return false
}

func (u *Window) cancelConfirmations() {
	u.confirmGesture.reset()
	if u.importExpanded {
		u.importExpanded, u.importWaiting = false, false
		u.modalReturnFocus = u.importReturn
	}
	if u.snapshot.RebuildConfirmation != nil {
		u.send(application.Command{Kind: "cancel-rebuild"})
	}
	if u.snapshot.TabConfirmation != nil {
		u.send(application.Command{Kind: "cancel-tab-close"})
	}
	if u.snapshot.StopConfirmation != nil {
		u.send(application.Command{Kind: "cancel-stop"})
	}
	if u.snapshot.StoreConfirmation != nil {
		u.send(application.Command{Kind: "cancel-store"})
	}
	if u.snapshot.WirelessConfirmation != nil {
		u.send(application.Command{Kind: "cancel-wireless"})
	}
	if u.snapshot.ToolConfirmation != nil {
		u.send(application.Command{Kind: "cancel-tool-confirmation"})
	}
	if u.snapshot.Features.Confirmation != nil {
		u.send(application.Command{Kind: "cancel-feature"})
	}
}
