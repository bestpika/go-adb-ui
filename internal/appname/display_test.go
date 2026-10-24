package appname

import "testing"

func TestNameSourcesAndAliasPriority(t *testing.T) {
	for _, tc := range []struct {
		name                          string
		n                             Name
		alias, text, original, locale string
	}{
		{"HTML優先", Name{Imported: "匯入名稱", CatalogTW: "帳本", Play: "Play"}, "", "匯入名稱", "匯入名稱", "und"},
		{"保護自訂名", Name{Imported: "匯入名稱", GlobalAlias: "別名"}, "", "別名", "匯入名稱", "und"},
		{"當次別名", Name{CatalogEN: "English", GlobalAlias: "舊"}, "自訂", "自訂", "English", "en"},
		{"既有帳本", Name{CatalogTW: "帳本", Play: "Play"}, "", "帳本", "帳本", "zh-TW"},
		{"未知語系不猜", Name{CatalogPlain: "原始名"}, "", "原始名", "原始名", "und"},
		{"Play退路", Name{Play: "商店名"}, "", "商店名", "商店名", "zh-TW"},
		{"不復活APK", Name{Local: "舊APK", Labels: map[string]string{"zh-TW": "舊APK"}}, "", "org.example.app", "", ""},
		{"只有ID", Name{Imported: "org.example.app"}, "", "org.example.app", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.n.Package = "org.example.app"
			got := tc.n.Choice(tc.alias)
			if got.Text != tc.text || got.Original != tc.original || got.Locale != tc.locale {
				t.Fatal(got)
			}
		})
	}
}
