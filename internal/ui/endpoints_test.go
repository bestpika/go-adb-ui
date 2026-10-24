package ui

import (
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget/material"
)

func TestEndpointSelectionOnlyFillsEditor(t *testing.T) {
	u := Window{theme: material.NewTheme()}
	u.snapshot.Settings.WiFiEndpoints = []string{"192.0.2.1:5555", "[2001:db8::1]:4321"}
	u.endpointRows()
	if len(u.endpointButtons) != 2 || len(u.forgetEndpointButtons) != 2 {
		t.Fatal("缺少位址／移除按鈕")
	}
	for _, endpoint := range u.snapshot.Settings.WiFiEndpoints {
		if u.endpointButtons[endpoint] == nil || u.forgetEndpointButtons[endpoint] == nil {
			t.Fatal("缺少位址／移除按鈕", endpoint)
		}
	}
	var ops op.Ops
	u.endpointButtons["192.0.2.1:5555"].Click()
	// Service is deliberately nil: filling a saved address must not send a command.
	u.updateEndpoints(layout.Context{Ops: &ops})
	if u.endpoint.Text() != "192.0.2.1:5555" {
		t.Fatal(u.endpoint.Text())
	}
	u.snapshot.Settings.WiFiEndpoints = nil
	u.endpointRows()
	if len(u.endpointButtons) != 0 || len(u.forgetEndpointButtons) != 0 {
		t.Fatal("遺留已移除項目")
	}
}
