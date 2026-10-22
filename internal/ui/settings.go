package ui

import (
	"encoding/json"
	"fmt"
	"strconv"

	"gioui.org/layout"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/config"
)

var tuningLabels = []string{
	"總覽週期，5～3600 秒", "排行週期，30～3600 秒", "指定 App 週期，10～3600 秒",
	"歷史保留，1～3650 天", "歷史容量目標，16～1048576 MiB", "APK 總傳輸上限，1～2048 MiB", "APK 查詢上限，5～300 秒",
	"低 RAM 觸發百分比，1～99", "低 RAM 恢復百分比，較高且不超過 100", "連續條件時間，30～3600 秒", "最少有效樣本，3～100 筆",
	"同 App 冷卻，60～86400 秒", "裝置停止間隔，5～3600 秒", "限次計算區間，60～86400 秒", "區間最多停止，1～10 次",
}

func tuningValues(t config.Tuning) []int64 {
	s := t.Safety
	return []int64{int64(t.OverviewSeconds), int64(t.RankingSeconds), int64(t.AppSeconds), int64(t.RetentionDays), t.HistoryMiB, t.APKMiB, int64(t.APKSeconds), int64(s.LowPercent), int64(s.RecoverPercent), int64(s.SustainSeconds), int64(s.MinSamples), int64(s.CooldownSeconds), int64(s.IntervalSeconds), int64(s.WindowSeconds), int64(s.MaxAttempts)}
}

func parseTuning(text []string) (config.Tuning, error) {
	if len(text) != len(tuningLabels) {
		return config.Tuning{}, fmt.Errorf("設定欄位不完整")
	}
	v := make([]int64, len(text))
	for i, s := range text {
		n, err := strconv.ParseInt(s, 10, 32)
		if err != nil || n < 0 {
			return config.Tuning{}, fmt.Errorf("%s：請輸入非負整數", tuningLabels[i])
		}
		v[i] = n
	}
	t := config.Tuning{OverviewSeconds: int(v[0]), RankingSeconds: int(v[1]), AppSeconds: int(v[2]), RetentionDays: int(v[3]), HistoryMiB: v[4], APKMiB: v[5], APKSeconds: int(v[6]), Safety: config.Safety{LowPercent: int(v[7]), RecoverPercent: int(v[8]), SustainSeconds: int(v[9]), MinSamples: int(v[10]), CooldownSeconds: int(v[11]), IntervalSeconds: int(v[12]), WindowSeconds: int(v[13]), MaxAttempts: int(v[14])}}
	_, err := config.Default().WithTuning(t)
	return t, err
}

func (u *Window) tuningRows() []layout.Widget {
	rows := []layout.Widget{u.text("調整採樣、保存與安全參數：保存會停止目前監測並撤銷全部副作用授權，須重新選取裝置。請先結束遊戲並完成商店復原。縮短歷史保存會在後續清理移除舊採樣，但不刪必要稽核與復原資料。")}
	for i, label := range tuningLabels {
		rows = append(rows, u.text(label), u.editor(&u.tuningEditors[i], label))
	}
	return append(rows, material.Button(u.theme, &u.saveTuning, "保存參數並撤銷授權及停止目前監測").Layout)
}

func (u *Window) submitTuning() {
	texts := make([]string, len(tuningLabels))
	for i := range texts {
		texts[i] = u.tuningEditors[i].Text()
	}
	t, err := parseTuning(texts)
	if err != nil {
		u.localMessage = err.Error()
		return
	}
	b, err := json.Marshal(t)
	if err != nil {
		u.localMessage = err.Error()
		return
	}
	u.send(application.Command{Kind: "settings", Text: string(b), Confirmed: true})
}
