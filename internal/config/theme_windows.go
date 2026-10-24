package config

import "golang.org/x/sys/windows/registry"

// SystemDark reads the Windows application preference, not the taskbar theme.
// Missing or unreadable preferences safely fall back to light without writes.
func SystemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	n, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && n == 0
}
