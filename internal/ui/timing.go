package ui

import (
	"fmt"
	"time"

	"github.com/bestpika/go-adb-ui/internal/app"
)

// Freshness is display-only. Rule decisions continue to use original samples.
func freshness(now, started time.Time, period time.Duration, selected, valid bool) string {
	if started.IsZero() {
		return "尚無有效資料"
	}
	if !selected {
		return "監測已停止，僅顯示舊值"
	}
	if now.Before(started) {
		return "時間異常，不視為即時資料"
	}
	if !valid {
		return "最近查詢失敗／無效，僅顯示舊值"
	}
	if period <= 0 || now.Sub(started) > 2*period {
		return "資料已過期"
	}
	return "資料仍在新鮮度範圍內"
}

func timingText(name string, period time.Duration, t app.SamplingTiming) string {
	interval := "尚無兩輪資料"
	if t.Interval > 0 {
		interval = t.Interval.Round(time.Millisecond).String()
	}
	state := map[string]string{"running": "查詢中", "valid": "有效", "error": "失敗", "completed": "批次結束，各 App 狀態另列"}[t.Status]
	if state == "" {
		state = "尚未查詢"
	}
	// Ignore ordinary timer jitter; always show the measured interval itself.
	if period > 0 && t.Interval > period+max(period/10, 100*time.Millisecond) {
		state += "；實際間隔超過設定週期"
	}
	duration := "尚無完成查詢"
	if !t.Completed.IsZero() {
		duration = t.Duration.Round(time.Millisecond).String()
	}
	return fmt.Sprintf("%s：設定 %s／最近起始間隔 %s／最近耗時 %s／略過 %d 輪；%s。", name, period, interval, duration, t.Skipped, state)
}
