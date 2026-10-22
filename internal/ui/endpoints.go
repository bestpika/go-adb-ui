package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

func (u *Window) updateEndpoints(gtx layout.Context) {
	if u.saveEndpoint.Clicked(gtx) {
		u.send(application.Command{Kind: "save-endpoint", Text: u.endpoint.Text()})
	}
	for endpoint, button := range u.endpointButtons {
		if button.Clicked(gtx) {
			u.endpoint.SetText(endpoint)
			u.localMessage = "已填入記憶位址；請核對網路與連線埠，再按手動連線。未傳送 ADB 命令。"
		}
	}
	for endpoint, button := range u.forgetEndpointButtons {
		if button.Clicked(gtx) {
			u.send(application.Command{Kind: "forget-endpoint", Text: endpoint})
		}
	}
}

func (u *Window) endpointRows() []layout.Widget {
	rows := []layout.Widget{u.text("記憶 Wi-Fi 連線位址：只供手動填入，不自動連線、不掃網段，不保存配對碼。位址不是手機身分；手機可能更換 IP 或連線埠。"), material.Button(u.theme, &u.saveEndpoint, "記憶下方輸入的 IP:連線埠，不連線").Layout}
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
		rows = append(rows, material.Button(u.theme, u.endpointButtons[endpoint], "填入 "+endpoint+"，不連線").Layout, material.Button(u.theme, u.forgetEndpointButtons[endpoint], "移除記憶 "+endpoint+"，不斷線").Layout)
	}
	for endpoint := range u.endpointButtons {
		if !live[endpoint] {
			delete(u.endpointButtons, endpoint)
			delete(u.forgetEndpointButtons, endpoint)
		}
	}
	return rows
}
