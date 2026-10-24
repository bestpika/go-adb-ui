package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

func (u *Window) updateEndpoints(gtx layout.Context) {
	if u.saveEndpoint.Clicked(gtx) {
		u.send(application.Command{Kind: "save-endpoint", Text: u.endpoint.Text()})
	}
	for endpoint, button := range u.endpointButtons {
		if button.Clicked(gtx) {
			u.endpoint.SetText(endpoint)
			u.pairing.SetText("")
			u.localMessage = "已填入位址，尚未連線；請核對後手動連線。"
		}
	}
	for endpoint, button := range u.forgetEndpointButtons {
		if button.Clicked(gtx) {
			u.send(application.Command{Kind: "forget-endpoint", Text: endpoint})
		}
	}
}

func (u *Window) endpointRows() []layout.Widget {
	rows := []layout.Widget{u.actions(u.iconButton(&u.saveEndpoint, iconSave, "記憶位址，不連線"), u.help("endpoints", "位址僅供手動填入，不自動連線、不存配對碼；IP 不是手機身分。"))}
	if u.endpointButtons == nil {
		u.endpointButtons = map[string]*widget.Clickable{}
		u.forgetEndpointButtons = map[string]*widget.Clickable{}
	}
	live := map[string]bool{}
	for _, endpoint := range u.snapshot.Settings.WiFiEndpoints {
		live[endpoint] = true
		if u.endpointButtons[endpoint] == nil {
			u.endpointButtons[endpoint] = &widget.Clickable{}
			u.forgetEndpointButtons[endpoint] = &widget.Clickable{}
		}
		rows = append(rows, u.fields(u.text(endpoint), u.actions(u.iconButton(u.endpointButtons[endpoint], iconDone, "填入 "+endpoint+"，不連線"), u.iconButton(u.forgetEndpointButtons[endpoint], iconDelete, "移除記憶 "+endpoint+"，不斷線"))))
	}
	for endpoint := range u.endpointButtons {
		if !live[endpoint] {
			delete(u.endpointButtons, endpoint)
			delete(u.forgetEndpointButtons, endpoint)
		}
	}
	return rows
}
