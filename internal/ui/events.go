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
		u.text("稽核查詢：預設目前裝置及 Android 使用者；套件／種類／結果留白表示不限。每頁 100 筆，完整原因可展開。"),
		material.CheckBox(u.theme, &u.eventAll, "明確查詢全部裝置與使用者").Layout,
		u.editor(&u.eventRange, "稽核時間範圍 1m 至 720h，留白 24h"),
		u.editor(&u.eventPackage, "稽核套件名稱，精確比對"),
		u.editor(&u.eventKind, "種類，例如 force-stop 或 tcpip"),
		u.editor(&u.eventResult, "結果，例如 success、unknown、prepared、aborted"),
		material.Button(u.theme, &u.events, "依篩選重新查詢稽核").Layout,
	}
	p := u.snapshot.EventPage
	if p == nil {
		return rows
	}
	scope := "全部裝置／使用者"
	if p.Filter.User != nil {
		scope = fmt.Sprintf("裝置 %s／使用者 %d", p.Filter.Device, *p.Filter.User)
	}
	rows = append(rows, u.text(fmt.Sprintf("已載入範圍：%s；%s 至 %s；套件 %q／種類 %q／結果 %q。以下不是隨目前選取裝置自動變動的資料。", scope, p.Filter.From.Local().Format("2006-01-02 15:04:05"), p.Filter.To.Local().Format("2006-01-02 15:04:05"), p.Filter.Package, p.Filter.Kind, p.Filter.Result)), u.text("依稽核編號遞減分頁；時間是紀錄／終態時間，不一定是手機實際完成時刻。分頁期間狀態仍可能更新，重新查詢可取得最新狀態。"))
	if u.eventButtons == nil {
		u.eventButtons = map[int64]*widget.Clickable{}
	}
	keep := map[int64]bool{}
	for _, e := range p.Events {
		keep[e.ID] = true
		if u.eventButtons[e.ID] == nil {
			u.eventButtons[e.ID] = &widget.Clickable{}
		}
		rows = append(rows, u.text(fmt.Sprintf("#%d　%s　%s　%s　%s", e.ID, e.At.Local().Format("2006-01-02 15:04:05"), e.Kind, e.Package, e.Result)), material.Button(u.theme, u.eventButtons[e.ID], "展開／收合完整原因及決策證據").Layout)
		if u.eventExpanded == e.ID {
			rows = append(rows, u.text(fmt.Sprintf("裝置：%s\nAndroid 使用者：%d\n連線工作階段：%s\n套件：%s\n完整原因／決策證據：\n%s", e.Device, e.User, e.Session, e.Package, e.Detail)))
		}
	}
	for id := range u.eventButtons {
		if !keep[id] {
			delete(u.eventButtons, id)
		}
	}
	if len(p.Events) == 0 {
		rows = append(rows, u.text("此範圍沒有稽核事件；不代表其他時間或裝置沒有事件。"))
	}
	if p.NextID != 0 {
		rows = append(rows, material.Button(u.theme, &u.eventNext, "讀取下一頁較舊稽核；沿用已載入篩選").Layout)
	}
	return rows
}
