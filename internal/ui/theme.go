package ui

import (
	"fmt"

	"gioui.org/layout"
	"github.com/bestpika/go-adb-ui/internal/config"
)

var themeModes = [...]string{config.ThemeSystem, config.ThemeLight, config.ThemeDark}

func themeLabel(mode string) string {
	switch mode {
	case config.ThemeLight:
		return "淺色"
	case config.ThemeDark:
		return "深色"
	default:
		return "跟隨系統"
	}
}

func nextTheme(mode string) string {
	switch mode {
	case config.ThemeSystem:
		return config.ThemeLight
	case config.ThemeLight:
		return config.ThemeDark
	default:
		return config.ThemeSystem
	}
}

func (u *Window) themeAction() layout.Widget {
	mode := u.snapshot.Settings.Theme
	icon := iconSystem
	if mode == config.ThemeLight {
		icon = iconLight
	} else if mode == config.ThemeDark {
		icon = iconDark
	}
	return u.iconButton(&u.themeButton, icon, fmt.Sprintf("%s → %s", themeLabel(mode), themeLabel(nextTheme(mode))))
}

func (u *Window) themeRows() []layout.Widget {
	return []layout.Widget{u.helpHeading("theme", "介面主題", "系統模式只在啟動時偵測，選回套用啟動樣本；手動偏好會記憶。"),
		u.controls(u.choice(&u.themeChoices[0], "跟隨系統", u.snapshot.Settings.Theme == config.ThemeSystem), u.choice(&u.themeChoices[1], "淺色", u.snapshot.Settings.Theme == config.ThemeLight), u.choice(&u.themeChoices[2], "深色", u.snapshot.Settings.Theme == config.ThemeDark))}
}
