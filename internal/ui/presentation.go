package ui

import "strings"

func statusParts(parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, v := range parts {
		if strings.TrimSpace(v) != "" {
			out = append(out, v)
		}
	}
	return strings.Join(out, " · ")
}
func statusLabel(v string) string {
	labels := map[string]string{"idle": "尚未開始", "pending": "等待處理", "starting": "正在開始", "running": "進行中", "loading": "查詢中", "ready": "已完成", "complete": "已完成", "failed": "失敗", "canceled": "已取消", "canceling": "正在取消", "stopped": "已停止", "starting-monitor": "核對裝置中", "device": "已連線", "offline": "離線", "unauthorized": "尚未授權", "disconnected": "已中斷", "unknown": "尚未確認", "unknown_owner": "來源未確認", "explicit_uid": "來源 UID 已核對", "shared_uid": "共用 UID，無法區分來源", "request_unconfirmed": "啟動請求，結果未確認", "success": "已完成", "skipped": "未執行", "prepared": "等待核對", "disabled": "已停用", "restoring": "正在啟用", "restored": "已恢復原始狀態", "aborted": "未執行", "active": "進行中", "valid": "有效", "not_running": "未執行", "partial": "資料不完整", "unsupported": "不支援", "permission": "權限不足", "denied": "未獲授權", "interrupted": "已中斷", "game": "遊戲連動", "independent": "手動停用"}
	if v == "" {
		return ""
	}
	if label, ok := labels[v]; ok {
		return label
	}
	return "尚未確認"
}
func boolLabel(v bool) string {
	if v {
		return "已啟用"
	}
	return "未啟用"
}

func shortTooltip(s string) string {
	if i := strings.IndexAny(s, "：；，\n"); i >= 0 {
		s = s[:i]
	}
	r := []rune(s)
	if len(r) > 24 {
		s = string(r[:23]) + "…"
	}
	return s
}
