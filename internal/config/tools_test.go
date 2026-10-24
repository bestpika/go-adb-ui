package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToolDirectoryDefaultAndPersistence(t *testing.T) {
	s := Default()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root, err := s.ToolDirectory()
	if err != nil || root != filepath.Join(filepath.Dir(exe), "tools") {
		t.Fatal(root, err)
	}
	s.ToolsDirectory = filepath.Join(t.TempDir(), "中文 空白目錄")
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := Save(p, s); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	root, err = loaded.ToolDirectory()
	if err != nil || root != s.ToolsDirectory {
		t.Fatal(root, err)
	}
	s.ToolsDirectory = "relative"
	if s.Validate() == nil {
		t.Fatal("接受相對路徑")
	}
}
