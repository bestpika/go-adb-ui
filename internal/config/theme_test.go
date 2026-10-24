package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestThemeMigrationAndPersistence(t *testing.T) {
	for _, tc := range []struct {
		name, json, mode string
	}{
		{"missing-file", "", ThemeSystem},
		{"unset", `{}`, ThemeSystem},
		{"legacy-light", `{"Dark":false}`, ThemeLight},
		{"legacy-dark", `{"Dark":true}`, ThemeDark},
		{"legacy-case", `{"dark":true}`, ThemeDark},
		{"system-overrides-dark", `{"Theme":"system","Dark":true}`, ThemeSystem},
		{"light-overrides-dark", `{"Theme":"light","Dark":true}`, ThemeLight},
		{"dark-overrides-light", `{"Theme":"dark","Dark":false}`, ThemeDark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			if tc.json != "" {
				if err := os.WriteFile(path, []byte(tc.json), 0600); err != nil {
					t.Fatal(err)
				}
			}
			s, err := Load(path)
			if err != nil || s.Theme != tc.mode {
				t.Fatal(s.Theme, err)
			}
			for _, systemDark := range []bool{false, true} {
				s.ResolveTheme(systemDark)
				want := tc.mode == ThemeDark || tc.mode == ThemeSystem && systemDark
				if s.Dark != want {
					t.Fatal("主題與啟動樣本不符", s)
				}
				if err := Save(path, s); err != nil {
					t.Fatal(err)
				}
				reopened, err := Load(path)
				if err != nil || reopened.Theme != tc.mode {
					t.Fatal(reopened, err)
				}
				// A saved effective Dark must never turn system into a fixed choice.
				reopened.ResolveTheme(!systemDark)
				if reopened.Dark != (tc.mode == ThemeDark || tc.mode == ThemeSystem && !systemDark) {
					t.Fatal("跟隨系統被保存的亮暗值固定", reopened)
				}
			}
		})
	}
}

func TestInvalidThemeRejected(t *testing.T) {
	for _, mode := range []string{"", "auto", "DARK"} {
		s := Default()
		s.Theme = mode
		if err := Save(filepath.Join(t.TempDir(), "settings.json"), s); err == nil {
			t.Fatal("接受無效主題", mode)
		}
	}
}
