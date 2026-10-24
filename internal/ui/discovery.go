package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"
	application "github.com/bestpika/go-adb-ui/internal/app"
)

func (u *Window) updateDiscovery(gtx layout.Context) {
	if u.discover.Clicked(gtx) {
		u.send(application.Command{Kind: "discover-services"})
	}
	if u.cancelDiscover.Clicked(gtx) {
		u.send(application.Command{Kind: "cancel-discovery"})
	}
	for _, s := range u.snapshot.Discovery.Services {
		if b := u.discoveryButtons[discoveryKey(s.Name, s.Kind, s.Endpoint)]; b != nil && b.Clicked(gtx) {
			if s.Kind == "connect" {
				if !u.snapshot.Discovery.Connecting {
					u.send(application.Command{Kind: "connect-service", Package: s.Name, Text: s.Endpoint, RequestID: u.snapshot.Discovery.ID})
				}
				continue
			}
			u.endpoint.SetText(s.Endpoint)
			u.pairing.SetText("")
			u.localMessage = "已填入配對位址，尚未配對；請核對並手動操作"
			if s.Kind == "pair" {
				u.localMessage += "，並輸入六位配對碼"
			}
		}
	}
}

func discoveryKey(name, kind, endpoint string) string { return name + "/" + kind + "/" + endpoint }

func (u *Window) discoveryRows() []layout.Widget {
	rows := []layout.Widget{u.helpHeading("mdns", "區網 ADB 服務", "只列裝置已公告服務，不掃描網段。連線列按立即連線直接連到該端點，不改欄位或使用配對碼；配對列只填位址，仍須六位碼。探索本身不連線。IP 與名稱不是手機身分，開標籤時另核對；不重設共用 ADB。"), u.actions(func(gtx layout.Context) layout.Dimensions {
		if u.snapshot.Discovery.Status == "running" || u.snapshot.Discovery.Connecting {
			gtx = gtx.Disabled()
		}
		return u.iconAction(&u.discover, iconRefresh, "探索 ADB 服務", "手動探索已公告服務", false, false)(gtx)
	})}
	if u.snapshot.Discovery.Status == "running" {
		rows = append(rows, u.iconAction(&u.cancelDiscover, iconBack, "取消探索", "取消當次探索", false, false))
	}
	if u.snapshot.Discovery.Detail != "" {
		rows = append(rows, u.note(u.snapshot.Discovery.Detail))
	}
	if u.snapshot.Discovery.ConnectDetail != "" {
		rows = append(rows, u.text(u.snapshot.Discovery.ConnectEndpoint+" · "+u.snapshot.Discovery.ConnectDetail))
	}
	if u.discoveryButtons == nil {
		u.discoveryButtons = map[string]*widget.Clickable{}
	}
	keep := map[string]bool{}
	for _, s := range u.snapshot.Discovery.Services {
		key := discoveryKey(s.Name, s.Kind, s.Endpoint)
		keep[key] = true
		if u.discoveryButtons[key] == nil {
			u.discoveryButtons[key] = &widget.Clickable{}
		}
		kind := "連線"
		if s.Kind == "pair" {
			kind = "配對"
		}
		label, description := "立即連線", "連到此列端點，不使用上方位址或配對碼"
		if s.Kind == "pair" {
			label, description = "填入配對位址", "只填入位址，不派發配對或連線"
		}
		button := u.discoveryButtons[key]
		rows = append(rows, u.card(u.text(kind+" · "+s.Endpoint), u.note(s.Name), func(gtx layout.Context) layout.Dimensions {
			if s.Kind == "connect" && u.snapshot.Discovery.Connecting {
				gtx = gtx.Disabled()
			}
			return u.iconAction(button, iconWiFi, label, description, false, false)(gtx)
		}))
	}
	for key := range u.discoveryButtons {
		if !keep[key] {
			delete(u.discoveryButtons, key)
		}
	}
	return rows
}
