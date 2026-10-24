package ui

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/layout"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

// These are observed outcomes, not promises of Android command support.
func capabilityLines(v application.View, now time.Time, s application.Snapshot) []string {
	if v.Serial == "" {
		return nil
	}
	lines := []string{"裝置狀態：" + statusLabel(v.State), "總覽：" + freshness(now, v.Started, time.Duration(s.Settings.OverviewSeconds)*time.Second, v.Selected, v.Error == "")}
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
		lines = append(lines, "指定 App："+statusParts(r.Package, statusLabel(r.Status), r.Detail))
	}
	if v.Root == nil {
		lines = append(lines, "root：本連線尚未查詢，不自動探測或提權")
	} else {
		lines = append(lines, "root："+statusParts(statusLabel(v.Root.Status), v.Root.Detail))
	}
	return lines
}

func (u *Window) diagnosticRows(v application.View) []layout.Widget {
	rows := []layout.Widget{u.actions(u.iconButton(&u.refreshDiagnostic, iconRefresh, "讀取本機診斷，不探測手機"), u.help("logs", "日誌每份 2 MiB、另留三份；只讀末段 64 KiB，不上傳，分享前請遮蔽敏感資訊。")), u.helpHeading("maintenance", "本機維護", "只回收空頁；需資料量兩倍加 16 MiB 空間，最多 20 秒，可取消，不自動恢復監測。")}
	rows = append(rows, u.text("請先結束遊戲並完成復原；整理會停止監測、撤銷授權，不刪紀錄。"))
	if u.snapshot.Maintenance {
		rows = append(rows, u.iconButton(&u.cancelReclaim, iconStop, "取消資料庫整理"))
	} else {
		rows = append(rows, u.safety(&u.reclaimDatabase, iconWarning, "整理資料庫", "先確認，再停止監測、撤銷授權並回收資料庫空間"))
	}
	if d := u.snapshot.LocalDiagnostic; d != nil {
		rows = append(rows, u.text(fmt.Sprintf("關於：%s　%s\n讀取時間：%s\n資料：%s\n日誌：%s\n讀取當時急停：%s", d.Version, d.Runtime, d.At.Local().Format(time.DateTime), d.Directory, d.LogPath, boolLabel(d.Emergency))))
		if d.LogError != "" {
			rows = append(rows, u.text(d.LogError))
		}
		if d.Truncated {
			rows = append(rows, u.text("僅顯示日誌末段，首行可能不完整。"))
		}
		if d.Log != "" {
			rows = append(rows, u.text("本機日誌：\n"+d.Log))
		}
	}
	if v.Serial != "" {
		rows = append(rows, u.helpRow("capabilities", "目前連線："+v.Serial, "只引用既有採樣，不額外探測；未查詢不等於不支援。"), u.text(strings.Join(capabilityLines(v, time.Now(), u.snapshot), "\n")))
	}
	return rows
}
