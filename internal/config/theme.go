package config

const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

func ValidTheme(mode string) bool {
	return mode == ThemeSystem || mode == ThemeLight || mode == ThemeDark
}

// ResolveTheme only uses the startup sample; saving system must not pin Dark.
func (s *Settings) ResolveTheme(systemDark bool) {
	s.Dark = s.Theme == ThemeDark || s.Theme == ThemeSystem && systemDark
}
