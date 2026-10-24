package app

import (
	"path/filepath"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func TestGlobalAliasMigrationOverwriteClearAndRestart(t *testing.T) {
	dir, id := t.TempDir(), "org.example.app"
	s := config.Default()
	s.LocalizedAliases["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/0/"+id+"/zh-TW"] = "手機甲"
	s.LocalizedAliases["bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb/10/"+id+"/en"] = "Phone B"
	if err := config.Save(filepath.Join(dir, "settings.json"), s); err != nil {
		t.Fatal(err)
	}
	a, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { a.Close() }()
	a.smoke = false
	if len(a.features.Catalog.LegacyAliases[id]) != 2 {
		t.Fatal("舊手機別名未完整保留", a.features.Catalog)
	}
	if err = a.command(Command{Kind: "alias", Serial: "phone-one", Package: id, Text: "名稱甲"}); err != nil {
		t.Fatal(err)
	}
	if err = a.command(Command{Kind: "alias", Serial: "phone-two", Package: id, Locale: "en", Text: "新名稱"}); err != nil {
		t.Fatal(err)
	}
	for _, serial := range []string{"phone-one", "phone-two"} {
		v := View{Serial: serial, Names: map[string]appname.Name{id: {Package: id, Imported: "原名"}}, Installed: []device.Installed{{Package: id}}}
		if got := a.nameChoiceLocked(v, id); got.Text != "新名稱" || got.Original != "原名" {
			t.Fatal("手機間顯示不同", got)
		}
	}
	if err = a.catalogAlias(Command{Package: id, Text: ""}); err != nil {
		t.Fatal(err)
	}
	a.Close()
	a, err = Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if value, ok := a.features.Catalog.Aliases[id]; !ok || value != "" || len(a.features.Catalog.LegacyAliases) != 0 {
		t.Fatal("重開後舊別名復活", a.features.Catalog)
	}
	if len(a.settings.LocalizedAliases) != 2 {
		t.Fatal("遷移刪除原始手機資料")
	}
}

func TestGitHubMultipleAliasChoicesRejectBeforeStartingWorker(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	c := catalog.Conflict{ID: "org.example.app", Local: "本機", Options: []string{"遠端甲", "遠端乙"}}
	p := &featureProof{Document: catalog.Document{Format: 2, Aliases: map[string]string{c.ID: c.Local}}}
	p.Conflicts = []catalog.Conflict{c}
	if err = a.uploadGitHub(p, map[string]bool{catalog.ConflictKey(c, "遠端甲"): true, catalog.ConflictKey(c, "遠端乙"): true}); err == nil {
		t.Fatal("接受同一 App 的多個名稱")
	}
	if a.features.SyncStatus == "running" || a.features.syncCancel != nil {
		t.Fatal("無效選擇啟動同步工作")
	}
}
