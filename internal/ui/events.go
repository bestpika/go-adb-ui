package ui

import (
	"encoding/json"
	"fmt"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

func (u *Window) queryEvents() {
	b, err := json.Marshal(application.EventRequest{All: u.eventAll.Value, Duration: u.eventRange.Text(), Package: u.eventPackage.Text(), Kind: u.eventKind.Text(), Result: u.eventResult.Text()})
	if err != nil {
		u.localMessage = err.Error()
		return
	}
	u.send(application.Command{Kind: "events", Serial: u.selected, Text: string(b)})
}

func (u *Window) eventRows() []layout.Widget {
	rows := []layout.Widget{
		u.helpHeading("audit-query", "稽核查詢", "預設目前裝置與使用者；篩選留白不限，每頁 100 筆，可展開原因。"),
		material.CheckBox(u.theme, &u.eventAll, "全部裝置與使用者").Layout,
		u.columns(u.editor(&u.eventRange, "時間範圍", "1m～720h；留白 24h"), u.appSelectionField(&u.pickerAudit, comparisonPackages(u.eventPackage.Text()))),
		u.columns(u.editor(&u.eventKind, "種類", "例如 force-stop"), u.editor(&u.eventResult, "結果", "例如 success 或 unknown")),
		u.iconPrimary(&u.events, iconSearch, "查詢稽核"),
	}
	p := u.snapshot.EventPage
	if p == nil {
		return rows
	}
	scope := "全部裝置／使用者"
	if p.Filter.User != nil {
		scope = fmt.Sprintf("裝置 %s／使用者 %d", p.Filter.Device, *p.Filter.User)
	}
	rows = append(rows, u.helpRow("audit-loaded", fmt.Sprintf("已載入：%s\n%s ～ %s\n套件 %q · 種類 %q · 結果 %q", scope, p.Filter.From.Local().Format("2006-01-02 15:04:05"), p.Filter.To.Local().Format("2006-01-02 15:04:05"), p.Filter.Package, p.Filter.Kind, p.Filter.Result), "已載入範圍不隨選取變動；依編號由新到舊，時間為紀錄時間，重查可更新結果。"))
	if u.eventButtons == nil {
		u.eventButtons = map[int64]*widget.Clickable{}
	}
	keep := map[int64]bool{}
	for _, e := range p.Events {
		keep[e.ID] = true
		if u.eventButtons[e.ID] == nil {
			u.eventButtons[e.ID] = &widget.Clickable{}
		}
		rows = append(rows, u.fields(u.tableRow(u.stack(u.text(e.Package), u.note(fmt.Sprintf("#%d · %s", e.ID, e.At.Local().Format("01-02 15:04:05")))), u.text(e.Kind), u.text(e.Result)), u.button(u.eventButtons[e.ID], "完整原因及決策證據")))
	}
	for id := range u.eventButtons {
		if !keep[id] {
			delete(u.eventButtons, id)
		}
	}
	if len(p.Events) == 0 {
		rows = append(rows, u.text("此查詢範圍沒有稽核事件。"))
	}
	if p.NextID != 0 {
		rows = append(rows, u.iconButton(&u.eventNext, iconNext, "下一頁，沿用查詢範圍"))
	}
	return rows
}
