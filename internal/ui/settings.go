package ui

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gioui.org/layout"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/config"
)

var tuningLabels = []string{
	"總覽週期 秒", "排行週期 秒", "App 週期 秒",
	"歷史保留 天", "歷史容量 MiB",
	"低 RAM 觸發 %", "低 RAM 恢復 %", "條件持續 秒", "最少樣本 筆",
	"App 冷卻 秒", "裝置停止間隔 秒", "限次區間 秒", "區間最多停止 次",
}

func tuningValues(t config.Tuning) []int64 {
	s := t.Safety
	return []int64{int64(t.OverviewSeconds), int64(t.RankingSeconds), int64(t.AppSeconds), int64(t.RetentionDays), t.HistoryMiB, int64(s.LowPercent), int64(s.RecoverPercent), int64(s.SustainSeconds), int64(s.MinSamples), int64(s.CooldownSeconds), int64(s.IntervalSeconds), int64(s.WindowSeconds), int64(s.MaxAttempts)}
}

func parseTuning(text []string) (config.Tuning, error) {
	if len(text) != len(tuningLabels) {
		return config.Tuning{}, fmt.Errorf("設定欄位不完整")
	}
	v := make([]int64, len(text))
	for i, s := range text {
		n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 32)
		if err != nil || n < 0 {
			return config.Tuning{}, fmt.Errorf("%s：請輸入非負整數", tuningLabels[i])
		}
		v[i] = n
	}
	t := config.Tuning{OverviewSeconds: int(v[0]), RankingSeconds: int(v[1]), AppSeconds: int(v[2]), RetentionDays: int(v[3]), HistoryMiB: v[4], Safety: config.Safety{LowPercent: int(v[5]), RecoverPercent: int(v[6]), SustainSeconds: int(v[7]), MinSamples: int(v[8]), CooldownSeconds: int(v[9]), IntervalSeconds: int(v[10]), WindowSeconds: int(v[11]), MaxAttempts: int(v[12])}}
	_, err := config.Default().WithTuning(t)
	return t, err
}

func (u *Window) tuningRows() []layout.Widget {
	rows := []layout.Widget{u.card(u.text("先結束遊戲並完成復原；保存會停止監測、撤權，須重新選取裝置。"))}
	texts := make([]string, len(tuningLabels))
	dirty := false
	for i, n := range tuningValues(u.snapshot.Settings.Tuning()) {
		texts[i] = u.tuningEditors[i].Text()
		dirty = dirty || texts[i] != strconv.FormatInt(n, 10)
	}
	state := "已保存"
	if dirty {
		state = "草稿未保存，尚未生效"
	}
	rows = append(rows, u.text(state))
	groups := []struct {
		start, end int
		title      string
		help       string
	}{{0, 3, "採樣週期", "各項獨立排程；忙碌時略過，不補送過期查詢。"},
		{3, 5, "歷史保存", "容量為清理目標；縮短期限會清舊採樣，不刪必要稽核與未結案復原。"},
		{5, 13, "自動停止限制", "恢復百分比須高於觸發值；持續、冷卻與限次需同時滿足，保存不啟用自動停止。"}}
	for _, g := range groups {
		rows = append(rows, u.helpHeading(fmt.Sprintf("tuning-%d", g.start), g.title, g.help))
		fields := make([]layout.Widget, 0, g.end-g.start)
		for i := g.start; i < g.end; i++ {
			fields = append(fields, u.tuningField(i))
		}
		rows = append(rows, u.responsiveRow(480, layout.Start, fields...))
	}
	if _, err := parseTuning(texts); err != nil {
		rows = append(rows, u.text("無法保存："+err.Error()))
	}
	return append(rows, u.safety(&u.saveTuning, iconSave, "保存並停止監測", "保存參數，停止監測並撤銷授權；須手動重新開始"))
}

var tuningBounds = [13][2]int64{{5, 3600}, {30, 3600}, {10, 3600}, {1, 3650}, {16, 1048576}, {1, 99}, {2, 100}, {30, 3600}, {3, 100}, {60, 86400}, {5, 3600}, {60, 86400}, {1, 10}}

func (u *Window) tuningField(i int) layout.Widget {
	field := u.editor(&u.tuningEditors[i], tuningLabels[i], fmt.Sprintf("%d～%d", tuningBounds[i][0], tuningBounds[i][1]))
	n, err := strconv.ParseInt(strings.TrimSpace(u.tuningEditors[i].Text()), 10, 32)
	if err != nil || n < tuningBounds[i][0] || n > tuningBounds[i][1] {
		return u.stack(field, u.text(fmt.Sprintf("請輸入 %d～%d 的整數", tuningBounds[i][0], tuningBounds[i][1])))
	}
	return field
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
