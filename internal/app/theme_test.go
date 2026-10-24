package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/config"
)

func TestThemeStartupAndCommands(t *testing.T) {
	for _, startupDark := range []bool{false, true} {
		a, err := Open(t.TempDir(), true)
		if err != nil {
			t.Fatal(err)
		}
		if a.settings.Theme != config.ThemeSystem || a.settings.Dark != a.systemDark {
			t.Fatal("未指定時未使用系統啟動樣本")
		}
		// Replace only the cached sample, never touch the user's Windows registry.
		a.systemDark = startupDark
		stop := &StopConfirmation{Token: "unchanged", Expires: time.Now().Add(time.Minute)}
		a.stopConfirmation = stop
		a.views["fixture"] = View{Selected: true, AutomationMode: "armed"}
		for _, mode := range []string{config.ThemeDark, config.ThemeLight, config.ThemeSystem} {
			if err := a.command(Command{Kind: "theme", Text: mode}); err != nil {
				t.Fatal(err)
			}
			want := mode == config.ThemeDark || mode == config.ThemeSystem && startupDark
			if a.settings.Theme != mode || a.settings.Dark != want {
				t.Fatal(a.settings)
			}
			if a.stopConfirmation != stop || !a.views["fixture"].Selected || a.views["fixture"].AutomationMode != "armed" || a.executor.Emergency.Load() {
				t.Fatal("呈現偏好改變操作目標或授權")
			}
			s, err := config.Load(filepath.Join(a.directory, "settings.json"))
			if err != nil || s.Theme != mode {
				t.Fatal(s, err)
			}
		}
		if err := a.command(Command{Kind: "theme", Text: "invalid"}); err == nil || a.settings.Theme != config.ThemeSystem || a.settingsError != "" {
			t.Fatal("主題輸入錯誤不可改偏好或視為保存故障")
		}
		a.Close()
	}
}

func TestThemePreferenceSurvivesReopen(t *testing.T) {
	for _, mode := range []string{config.ThemeLight, config.ThemeDark, config.ThemeSystem} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			a, err := Open(dir, true)
			if err != nil {
				t.Fatal(err)
			}
			err = a.command(Command{Kind: "theme", Text: mode})
			a.Close()
			if err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(dir, true)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			wantDark := mode == config.ThemeDark || mode == config.ThemeSystem && reopened.systemDark
			if reopened.settings.Theme != mode || reopened.settings.Dark != wantDark {
				t.Fatal("重開後未沿用偏好或重新解析系統亮暗", reopened.settings)
			}
		})
	}
}
