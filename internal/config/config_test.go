package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSettingsClone(t *testing.T) {
	full := Default()
	full.GitHubRepo, full.GitHubFile = "owner/repo", "names.json"
	full.ADB, full.ToolsDirectory = "adb.exe", "tools"
	full.Dark, full.Theme, full.PlayConsent, full.AutoPlayNames = true, ThemeDark, true, true
	full.Devices = []string{"device/0"}
	full.WiFiEndpoints = []string{"192.0.2.1:5555"}
	full.Tracked["device/0"] = []string{"org.example.tracked"}
	full.Protected["device/0"] = []string{"org.example.protected"}
	full.ControlLists["device/0"] = []string{"org.example.control"}
	full.Aliases["org.example.app"] = "別名"
	full.LocalizedAliases["org.example.app/zh-TW"] = "繁中別名"
	full.Rules["device/0"] = Rules{Allowed: []string{"org.example.app"}, Thresholds: map[string]int64{"org.example.app": 1024}, Low: true}
	full.Tracked["nil"], full.Protected["empty"] = nil, []string{}
	full.Rules["empty"] = Rules{Allowed: []string{}, Thresholds: map[string]int64{}}
	for name, source := range map[string]Settings{
		"零值":   {},
		"空集合":  {Devices: []string{}, WiFiEndpoints: []string{}, Tracked: map[string][]string{}, Protected: map[string][]string{}, ControlLists: map[string][]string{}, Aliases: map[string]string{}, LocalizedAliases: map[string]string{}, Rules: map[string]Rules{}},
		"完整設定": full,
	} {
		t.Run(name, func(t *testing.T) {
			if copy := source.Clone(); !reflect.DeepEqual(source, copy) {
				t.Fatalf("複製改變設定內容或空集合：%+v", copy)
			}
		})
	}
	before, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	copy, other := full.Clone(), full.Clone()
	copy.Devices[0], copy.WiFiEndpoints[0] = "changed", "changed"
	copy.Tracked["device/0"][0] = "changed"
	copy.Protected["device/0"][0] = "changed"
	copy.ControlLists["device/0"][0] = "changed"
	copy.Aliases["org.example.app"] = "已修改"
	copy.LocalizedAliases["org.example.app/zh-TW"] = "已修改"
	rules := copy.Rules["device/0"]
	rules.Allowed[0], rules.Thresholds["org.example.app"] = "changed", 2048
	copy.Rules["new"] = Rules{Low: true}
	delete(copy.Tracked, "nil")
	delete(copy.Protected, "empty")
	delete(copy.ControlLists, "device/0")
	delete(copy.Rules, "empty")
	for name, unchanged := range map[string]Settings{"來源": full, "另一副本": other} {
		after, err := json.Marshal(unchanged)
		if err != nil {
			t.Fatal(err)
		}
		if string(before) != string(after) {
			t.Fatalf("修改副本影響%s：%s", name, after)
		}
	}
}

func TestNullCollectionsAreWritable(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	if e := os.WriteFile(p, []byte(`{"Tracked":null,"Protected":null,"Aliases":null,"ControlLists":null}`), 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Load(p)
	if e != nil {
		t.Fatal(e)
	}
	s.Tracked["device/0"] = []string{"org.example.game"}
	s.Protected["device/0"] = nil
	s.Aliases["org.example.game"] = "測試"
	s.ControlLists["0123456789abcdef0123456789abcdef/10"] = []string{"org.example.game"}
	if e := Save(p, s); e != nil {
		t.Fatal(e)
	}
}

func TestControlListsValidateScopeAndUniquePackages(t *testing.T) {
	for _, tc := range []struct {
		scope string
		pkgs  []string
	}{
		{"ip-address/0", []string{"org.example.app"}},
		{"0123456789abcdef0123456789abcdef/0", []string{"org.example.app", "org.example.app"}},
		{"0123456789abcdef0123456789abcdef/0", []string{"not a package"}},
	} {
		s := Default()
		s.ControlLists[tc.scope] = tc.pkgs
		if e := Save(filepath.Join(t.TempDir(), "settings.json"), s); e == nil {
			t.Fatalf("invalid control list accepted: %+v", tc)
		}
	}
}
