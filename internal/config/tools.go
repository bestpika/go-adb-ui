package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (s Settings) ToolDirectory() (string, error) {
	if s.ToolsDirectory != "" {
		if !filepath.IsAbs(s.ToolsDirectory) || strings.ContainsAny(s.ToolsDirectory, "\x00\r\n") {
			return "", fmt.Errorf("工具目錄須為完整路徑")
		}
		return filepath.Clean(s.ToolsDirectory), nil
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), "tools"), nil
}
