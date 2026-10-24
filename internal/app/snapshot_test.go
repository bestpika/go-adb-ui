package app

import (
	"encoding/json"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"github.com/bestpika/go-adb-ui/internal/config"
)

func TestPublishCopiesSettingsCatalogAndPackageMaps(t *testing.T) {
	const pkg = "org.example.app"
	settings := config.Default()
	settings.Tracked["device/0"] = []string{pkg}
	settings.Rules["device/0"] = config.Rules{Allowed: []string{pkg}, Thresholds: map[string]int64{pkg: 1024}}
	a := &Application{
		settings:     settings,
		activeADBKey: "fixed",
		Updates:      make(chan Snapshot, 1),
		views: map[string]View{"serial": {
			Serial:           "serial",
			SystemPackages:   map[string]bool{pkg: true},
			DisabledPackages: map[string]bool{pkg: true},
			Names:            map[string]appname.Name{pkg: {Labels: map[string]string{"zh-TW": "原名"}}},
		}},
		features: featureState{FeatureSnapshot: FeatureSnapshot{Catalog: catalog.Document{
			Format:        2,
			Entries:       []catalog.Entry{{ID: pkg, Locale: "zh-TW", Name: "原名", Variants: []string{"變體"}}},
			Aliases:       map[string]string{pkg: ""},
			LegacyAliases: map[string][]string{"org.example.other": {"待選"}},
		}}},
	}
	a.publish()
	first := <-a.Updates
	a.publish()
	second := <-a.Updates
	before, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	first.Settings.Tracked["device/0"][0] = "changed"
	rules := first.Settings.Rules["device/0"]
	rules.Allowed[0], rules.Thresholds[pkg] = "changed", 2048
	first.Features.Catalog.Entries[0].Name = "已修改"
	first.Features.Catalog.Entries[0].Variants[0] = "已修改"
	first.Features.Catalog.Aliases[pkg] = "已修改"
	first.Features.Catalog.LegacyAliases["org.example.other"][0] = "已修改"
	first.Devices[0].SystemPackages[pkg] = false
	first.Devices[0].DisabledPackages[pkg] = false
	first.Devices[0].Names[pkg].Labels["zh-TW"] = "已修改"
	a.publish()
	third := <-a.Updates
	for name, unchanged := range map[string]Snapshot{"既有快照": second, "後續快照": third} {
		after, err := json.Marshal(unchanged)
		if err != nil {
			t.Fatal(err)
		}
		if string(before) != string(after) {
			t.Fatalf("修改副本影響%s：%s", name, after)
		}
	}
}
