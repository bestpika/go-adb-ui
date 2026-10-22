package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

// These are observed outcomes, not promises of Android command support.
func capabilityLines(v application.View, now time.Time, s application.Snapshot) []string {
	lines := []string{"能力狀態只引用既有採樣；不額外執行手機指令，未查詢不等於不支援。", "裝置狀態：" + v.State, "總覽：" + freshness(now, v.Started, time.Duration(s.Settings.OverviewSeconds)*time.Second, v.Selected, v.Error == "")}
	if v.Overview.Available == nil {
		lines = append(lines, "MemAvailable：尚無可靠值，低記憶體規則不可據此執行")
	} else {
		lines = append(lines, "MemAvailable：最近採樣可取得；規則仍須核對新鮮度與其他防護")
	}
	lines = append(lines, "排行："+freshness(now, v.RankingStarted, time.Duration(s.Settings.RankingSeconds)*time.Second, v.Selected, v.RankingError == ""))
	if v.RankingError != "" {
		lines = append(lines, "排行錯誤："+v.RankingError)
	}
	for _, r := range v.Apps {
		lines = append(lines, "指定 App："+r.Package+"　"+r.Status+"　"+r.Detail)
	}
	if v.Root == nil {
		lines = append(lines, "root：本連線尚未查詢，不自動探測或提權")
	} else {
		lines = append(lines, "root："+v.Root.Status+"　"+v.Root.Detail)
	}
	return append(lines, "商店原值／default-state 與退出原因：僅在各自明確操作時核對；未探測不宣稱支援。")
}

func (u *Window) diagnosticRows(v application.View) []layout.Widget {
	rows := []layout.Widget{material.Button(u.theme, &u.refreshDiagnostic, "重新讀取本機診斷及日誌；不探測手機").Layout, u.text("日誌設定：每份 2 MiB，保留目前檔與三份輪替，合計目標 8 MiB；僅手動讀取目前檔最後 64 KiB，不自動上傳。內容可能包含路徑或錯誤資訊，分享前請遮蔽敏感資料。")}
	rows = append(rows, u.text("資料庫整理只回收空頁，不刪除仍保存的紀錄。需目前資料量兩倍加 16 MiB 空間；最多 20 秒，可取消。先結束遊戲與處理待復原；整理停止監測並撤銷授權，不自動重開。"))
	if u.snapshot.Maintenance {
		rows = append(rows, material.Button(u.theme, &u.cancelReclaim, "取消資料庫整理").Layout)
	} else {
		rows = append(rows, material.CheckBox(u.theme, &u.reclaimConsent, "我同意停止監測、撤銷授權並整理資料庫").Layout, material.Button(u.theme, &u.reclaimDatabase, "開始回收資料庫空間").Layout)
	}
	if d := u.snapshot.LocalDiagnostic; d != nil {
		rows = append(rows, u.text(fmt.Sprintf("關於：%s　%s\n讀取時間：%s\n資料：%s\n日誌：%s\n讀取當時急停：%t", d.Version, d.Runtime, d.At.Local().Format(time.DateTime), d.Directory, d.LogPath, d.Emergency)))
		if d.LogError != "" {
			rows = append(rows, u.text(d.LogError))
		}
		if d.Truncated {
			rows = append(rows, u.text("只呈現末段，開頭可能不是完整行；不是完整日誌匯出。"))
		}
		if d.Log != "" {
			rows = append(rows, u.text("本機日誌：\n"+d.Log))
		}
	}
	rows = append(rows, u.text("目前選取連線的觀察結果："+v.Serial), u.text(strings.Join(capabilityLines(v, time.Now(), u.snapshot), "\n")))
	return rows
}
