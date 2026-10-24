package catalog

import (
	"bytes"
	"slices"
	"testing"
)

func TestLegacyAliasesRequireOneChoiceAcrossDevicesAndLocales(t *testing.T) {
	id := "org.example.app"
	old := Document{Format: 1, Entries: []Entry{{ID: id, Locale: "zh-TW", Name: "原名", Alias: alias("名稱甲")}, {ID: id, Locale: "en", Name: "Original", Alias: alias("名稱乙")}}}
	d, err := ImportAliases(old, map[string][]string{id: {"名稱甲", "名稱丙"}})
	if err != nil || len(d.LegacyAliases[id]) != 3 || d.Aliases[id] != "" {
		t.Fatalf("舊值被擅自覆寫：%+v %v", d, err)
	}
	if _, err = Wire(d); err == nil {
		t.Fatal("未確認的不同名稱不可直接同步")
	}
	d, err = SetAlias(d, id, "唯一名稱")
	if err != nil || d.Aliases[id] != "唯一名稱" || len(d.LegacyAliases) != 0 || len(d.Entries) != 2 {
		t.Fatal(d, err)
	}
	d, err = ImportAliases(d, map[string][]string{id: {"名稱甲", "名稱乙"}})
	if err != nil || d.Aliases[id] != "唯一名稱" || len(d.LegacyAliases) != 0 {
		t.Fatal("已確認後再次匯入舊值")
	}
	d, err = SetAlias(d, id, "")
	d, err = ImportAliases(d, map[string][]string{id: {"名稱甲"}})
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := d.Aliases[id]; !ok || value != "" || len(d.LegacyAliases) != 0 {
		t.Fatal("清除標記遺失或舊值復活")
	}
	b, err := Wire(d)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(b)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := Wire(parsed)
	if err != nil || !bytes.Equal(b, b2) {
		t.Fatal("新格式不穩定", err)
	}
	if _, ok := parsed.Aliases[id]; !ok {
		t.Fatal("同步遺失清除標記")
	}
	merged, conflicts, err := Merge(parsed, old)
	if err != nil || merged.Aliases[id] != "" || len(merged.LegacyAliases) != 0 || len(conflicts) != 1 || len(conflicts[0].Options) != 2 {
		t.Fatal("舊遠端名稱覆蓋清除標記或未明示衝突", merged, conflicts, err)
	}
}

func TestIdenticalLegacyAliasesMergeAndRemoteChoicesStayExplicit(t *testing.T) {
	id := "org.example.app"
	d, err := ImportAliases(Document{Format: 1}, map[string][]string{id: {"同名", "同名"}})
	if err != nil || d.Aliases[id] != "同名" || len(d.LegacyAliases) != 0 {
		t.Fatal(d, err)
	}
	remote := Document{Format: 1, Entries: []Entry{{ID: id, Locale: "en", Alias: alias("Remote")}, {ID: id, Locale: "zh-TW", Alias: alias("遠端")}}}
	merged, conflicts, err := Merge(d, remote)
	if err != nil || merged.Aliases[id] != "同名" || len(conflicts) != 1 || !slices.Equal(conflicts[0].Options, []string{"Remote", "遠端"}) {
		t.Fatal(merged, conflicts, err)
	}
	if ConflictKey(conflicts[0], "Remote") == ConflictKey(conflicts[0], "遠端") {
		t.Fatal("不同候選使用相同確認鍵")
	}
	imported, _, err := Merge(Document{Format: 2}, remote)
	if err != nil || len(imported.LegacyAliases[id]) != 2 {
		t.Fatal("首次遠端多值被擅自挑選", imported, err)
	}
	for _, bad := range []Document{{Format: 2, Aliases: map[string]string{"invalid": "x"}}, {Format: 2, Aliases: map[string]string{id: "bad\nname"}}} {
		if _, err := Normalize(bad); err == nil {
			t.Fatal("接受無效自訂名稱")
		}
	}
}
