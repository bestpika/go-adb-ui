package catalog

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func alias(s string) *string { return &s }

func TestDocumentClone(t *testing.T) {
	full := Document{
		Format: 1,
		Entries: []Entry{
			{ID: "org.example.app", Locale: "zh-rTW", Name: "原名", Alias: alias("舊別名"), Variants: []string{"乙", "甲", "甲"}, Source: "APK"},
			{ID: "android", Locale: "und", Variants: []string{}},
		},
		Aliases:       map[string]string{"org.example.clear": ""},
		LegacyAliases: map[string][]string{"org.example.app": {"乙", "甲"}, "nil": nil, "empty": {}},
	}
	for name, source := range map[string]Document{
		"零值":     {},
		"空集合":    {Format: 2, Entries: []Entry{}, Aliases: map[string]string{}, LegacyAliases: map[string][]string{}},
		"未正規化帳本": full,
	} {
		t.Run(name, func(t *testing.T) {
			if copy := source.Clone(); !reflect.DeepEqual(source, copy) {
				t.Fatalf("複製改變格式、順序、內容或空集合：%+v", copy)
			}
		})
	}
	before, err := json.Marshal(full)
	if err != nil {
		t.Fatal(err)
	}
	copy, other := full.Clone(), full.Clone()
	copy.Entries[0].Name = "已修改"
	*copy.Entries[0].Alias = "已修改"
	copy.Entries[0].Variants[0] = "已修改"
	copy.Aliases["org.example.clear"] = "已修改"
	copy.LegacyAliases["org.example.app"][0] = "已修改"
	delete(copy.LegacyAliases, "nil")
	copy.LegacyAliases["new"] = []string{"新增"}
	for name, unchanged := range map[string]Document{"來源": full, "另一副本": other} {
		after, err := json.Marshal(unchanged)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, after) {
			t.Fatalf("修改副本影響%s：%s", name, after)
		}
		if value, ok := unchanged.Aliases["org.example.clear"]; !ok || value != "" {
			t.Fatalf("%s遺失清除標記", name)
		}
	}
}

func TestMergePreservesLocalesNamesAndAliasChoices(t *testing.T) {
	local := Document{Format: 1, Entries: []Entry{{ID: "org.example.app", Locale: "zh-rTW", Name: "原名", Alias: alias("本機別名"), Source: "APK"}, {ID: "org.example.app", Locale: "en", Name: "English"}}}
	remote := Document{Format: 1, Entries: []Entry{{ID: "org.example.app", Locale: "zh-TW", Name: "另一原名", Alias: alias("遠端別名")}, {ID: "org.other.app", Locale: "und", Name: "Other"}}}
	merged, conflicts, e := Merge(local, remote)
	if e != nil || len(merged.Entries) != 3 || len(conflicts) != 1 {
		t.Fatalf("merge: %+v %+v %v", merged, conflicts, e)
	}
	var found Entry
	for _, v := range merged.Entries {
		if v.ID == "org.example.app" && v.Locale == "zh-TW" {
			found = v
		}
	}
	if found.Name != "原名" || merged.Aliases[found.ID] != "本機別名" || len(found.Variants) != 1 {
		t.Fatalf("lost evidence: %+v", found)
	}
	a, e := Wire(merged)
	if e != nil || bytes.Contains(a, []byte(`"source"`)) {
		t.Fatalf("wire leak: %s %v", a, e)
	}
	parsed, e := Parse(a)
	if e != nil {
		t.Fatal(e)
	}
	b, _ := Wire(parsed)
	if !bytes.Equal(a, b) {
		t.Fatal("wire not stable")
	}
	merged.Aliases[found.ID] = "changed"
	if *local.Entries[0].Alias != "本機別名" {
		t.Fatal("aliased input")
	}
}
func TestCatalogStrictBoundsAndClearAlias(t *testing.T) {
	for _, text := range []string{`{"format":1,"entries":[],"secret":"x"}`, `{"format":3,"entries":[]}`, `{"format":1,"entries":[{"id":"org.example.app","locale":"und","name":"x","source":"phone"}]}`, `{"format":1,"entries":[]} {}`, strings.Repeat("x", MaxBytes+1)} {
		if _, e := Parse([]byte(text)); e == nil {
			t.Fatal("accepted invalid document")
		}
	}
	for _, lang := range []string{"", strings.Repeat("a", 64), "../en", "en--US"} {
		if _, e := CanonicalLocale(lang); e == nil {
			t.Fatalf("accepted locale %q", lang)
		}
	}
	for from, want := range map[string]string{"zh_rTW": "zh-TW", "b+zh+Hant+TW": "zh-Hant-TW", "ZH-tw": "zh-TW", "und": "und"} {
		v, e := CanonicalLocale(from)
		if e != nil || v != want {
			t.Fatalf("%s=%s %v", from, v, e)
		}
	}
	d, cs, e := Merge(Document{Format: 1, Entries: []Entry{{ID: "org.example.app", Locale: "und", Alias: alias("")}}}, Document{Format: 1, Entries: []Entry{{ID: "org.example.app", Locale: "und", Alias: alias("remote")}}})
	if e != nil || len(cs) != 1 || d.Aliases["org.example.app"] != "" {
		t.Fatal("explicit clear overwritten")
	}
}
