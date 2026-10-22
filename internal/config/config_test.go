package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNullCollectionsAreWritable(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	if e := os.WriteFile(p, []byte(`{"Tracked":null,"Protected":null,"Aliases":null}`), 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Load(p)
	if e != nil {
		t.Fatal(e)
	}
	s.Tracked["device/0"] = []string{"org.example.game"}
	s.Protected["device/0"] = nil
	s.Aliases["org.example.game"] = "測試"
	if e := Save(p, s); e != nil {
		t.Fatal(e)
	}
}
