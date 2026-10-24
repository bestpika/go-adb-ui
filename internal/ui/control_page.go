package ui

import (
	"fmt"
	"slices"
	"time"

	"gioui.org/layout"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

func (u *Window) controlMembers(v application.View) []string {
	return u.snapshot.Settings.ControlLists[fmt.Sprintf("%s/%d", v.Identity.ID, v.Identity.User)]
}
func (u *Window) saveControlMembers(v application.View, pkgs []string) bool {
	return u.send(application.Command{Kind: "control-list", Serial: v.Serial, Text: v.Connection, Packages: pkgs})
}
func (u *Window) updateControlList(gtx layout.Context) {
	v := u.current()
	members := u.controlMembers(v)
	for pkg := range u.controlSelected {
		if !slices.Contains(members, pkg) {
			delete(u.controlSelected, pkg)
		}
	}
	if u.controlAll.Clicked(gtx) {
		for _, pkg := range members {
			selection(u.controlSelected, pkg).Value = true
		}
	}
	if u.controlNone.Clicked(gtx) {
		for _, b := range u.controlSelected {
			b.Value = false
		}
	}
	if u.controlRemove.Clicked(gtx) {
		var keep []string
		for _, pkg := range members {
			if b := u.controlSelected[pkg]; b == nil || !b.Value {
				keep = append(keep, pkg)
			}
		}
		u.saveControlMembers(v, keep)
	}
}
func (u *Window) controlContent(gtx layout.Context) layout.Dimensions {
	v := u.current()
	members := slices.Clone(u.controlMembers(v))
	slices.Sort(members)
	columns := []desktopColumn{{minWidth: 400, weight: 1}, {minWidth: 160}, {minWidth: 400, weight: 1}}
	return u.desktopContent(gtx, u.ordinaryRows(), &u.controlTable, len(members), columns, func(gtx layout.Context, row, col int) layout.Dimensions {
		if row < 0 {
			return u.text([]string{"勾選 App", "目前狀態", "最近執行結果／限制"}[col])(gtx)
		}
		pkg := members[row]
		switch col {
		case 0:
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(u.check(selection(u.controlSelected, pkg), "")), layout.Flexed(1, u.appIdentity(v, pkg, u.nameChoice(v, pkg).Text)))
		case 1:
			state := "未核對"
			if v.DisabledPackages != nil {
				state = "已啟用"
				if v.DisabledPackages[pkg] {
					state = "已停用"
				}
			}
			if !slices.ContainsFunc(v.Installed, func(p device.Installed) bool { return p.Package == pkg }) {
				state = "不在目前安裝清單"
			}
			if pkg == playstore.Package && v.Store != nil {
				state = "已啟用"
				if v.Store.Enabled >= 2 {
					state = "已停用"
				}
				if storeActionReason(v) != "" {
					state = "待重新核對"
				}
			}
			return u.stack(u.note(appClassification(v, pkg)), u.note(state))(gtx)
		default:
			detail := appControlReason(v, pkg)
			var latest time.Time
			if pkg == playstore.Package {
				detail = "使用商店專屬安全流程，與商店頁共用紀錄"
				for _, o := range u.snapshot.Pending {
					if o.Device == v.Identity.ID && o.User == v.Identity.User {
						detail = statusParts(statusLabel(o.Status), o.Detail)
					}
				}
			}
			for _, o := range u.snapshot.Features.Controls {
				if o.Device == v.Identity.ID && o.User == v.Identity.User && o.Package == pkg && o.At.After(latest) {
					latest = o.At
					detail = statusLabel(o.Status)
					if o.Status == "unknown" {
						detail += " · 結果未知，不自動重送"
					}
				}
			}
			if u.snapshot.Features.BatchSerial == v.Serial {
				for _, r := range u.snapshot.Features.Batch {
					if r.Package == pkg {
						detail = statusParts(statusLabel(r.Status), r.Detail)
					}
				}
			}
			return u.note(detail)(gtx)
		}
	})
}
