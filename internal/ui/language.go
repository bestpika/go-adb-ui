package ui

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/appname"
)

func (u *Window) closeLanguage(gtx layout.Context) bool {
	if u.deviceUI != nil && u.installedUnit.open {
		u.installedUnit.open = false
		gtx.Execute(key.FocusCmd{Tag: &u.installedUnit.toggle})
		return true
	}
	return false
}
func localeLabel(v string) string {
	switch v {
	case "zh-TW":
		return "繁體中文"
	case "en":
		return "English"
	case "und", "":
		return "未指定語系"
	default:
		return v
	}
}
func (u *Window) nameChoice(v application.View, pkg string) appname.Choice {
	n := v.Names[pkg]
	n.Package = pkg
	n.GlobalAlias = u.snapshot.Features.Catalog.Aliases[pkg]
	return n.Choice("")
}
