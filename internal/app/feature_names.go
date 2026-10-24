package app

import (
	"context"
	"encoding/json"
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"strings"
	"time"
)

func (a *Application) importLegacyAliases() {
	old := map[string][]string{}
	for key, value := range a.settings.Aliases {
		parts := strings.Split(key, "/")
		old[parts[len(parts)-1]] = append(old[parts[len(parts)-1]], value)
	}
	for key, value := range a.settings.LocalizedAliases {
		parts := strings.Split(key, "/")
		if len(parts) >= 4 {
			old[parts[len(parts)-2]] = append(old[parts[len(parts)-2]], value)
		}
	}
	d, err := catalog.ImportAliases(a.features.Catalog, old)
	if err == nil {
		err = a.db.Put(a.ctx, "catalog", "all", d)
	}
	if err != nil {
		a.features.CatalogError = "舊別名整理未保存，保留原資料"
		return
	}
	a.features.Catalog = d
}

func (a *Application) importKnownNames() {
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	rows, e := a.db.NameRecords(ctx)
	if e != nil {
		a.features.CatalogError = "既有名稱快取匯入失敗，保留目前帳本"
		return
	}
	entries := map[string]catalog.Entry{}
	for _, raw := range rows {
		var n appname.Name
		if json.Unmarshal(raw, &n) != nil || n.Package == "" {
			continue
		}
		for lang, name := range n.Labels {
			appendNameEntry(entries, catalog.Entry{ID: n.Package, Locale: lang, Name: name, Source: "APK"})
		}
		if len(n.Labels) == 0 && n.Local != "" {
			appendNameEntry(entries, catalog.Entry{ID: n.Package, Locale: "und", Name: n.Local, Source: "APK"})
		}
		if n.Play != "" {
			appendNameEntry(entries, catalog.Entry{ID: n.Package, Locale: "zh-TW", Name: n.Play, Source: "Play"})
		}
	}
	if len(entries) == 0 {
		if e = a.db.DeleteLegacyNameCache(ctx); e != nil {
			a.features.CatalogError = "舊 APK 名稱快取清理失敗"
		}
		return
	}
	d := catalog.Document{Format: 1}
	for _, v := range entries {
		d.Entries = append(d.Entries, v)
	}
	if _, _, e = a.mergeCatalog(ctx, d); e != nil {
		a.features.CatalogError = "既有名稱快取匯入未完成，保留目前帳本"
		return
	}
	if e = a.db.DeleteLegacyNameCache(ctx); e != nil {
		a.features.CatalogError = "舊 APK 名稱快取清理失敗"
	}
}
func appendNameEntry(entries map[string]catalog.Entry, v catalog.Entry) {
	lang, e := catalog.CanonicalLocale(v.Locale)
	if e != nil {
		return
	}
	v.Locale = lang
	key := catalog.Key(v.ID, v.Locale)
	if old, ok := entries[key]; ok {
		if old.Name == "" {
			old.Name, old.Source = v.Name, v.Source
		} else if v.Name != "" && v.Name != old.Name {
			old.Variants = append(old.Variants, v.Name)
		}
		entries[key] = old
	} else {
		entries[key] = v
	}
}

func catalogName(index map[string]catalog.Entry, pkg string) (name, alias string) {
	var n appname.Name
	n.Package = pkg
	catalogLanguages(&n, index, pkg)
	choice := n.Choice("")
	if choice.Aliased {
		return choice.Original, choice.Text
	}
	if choice.Text != pkg {
		return choice.Text, ""
	}
	return "", ""
}

func catalogLanguages(n *appname.Name, index map[string]catalog.Entry, pkg string) {
	n.CatalogPlain = index[catalog.Key(pkg, "und")].Name
	n.CatalogTW, n.CatalogEN, n.AliasTW, n.AliasEN = "", "", "", ""
	for _, locale := range []string{"zh-TW", "zh-Hant-TW", "zh-Hant", "zh-HK"} {
		e := index[catalog.Key(pkg, locale)]
		if n.CatalogTW == "" {
			n.CatalogTW = e.Name
		}
	}
	for _, locale := range []string{"en", "en-US", "en-GB"} {
		e := index[catalog.Key(pkg, locale)]
		if n.CatalogEN == "" {
			n.CatalogEN = e.Name
		}
	}
}

func decorateNames(v *View, index map[string]catalog.Entry, aliases map[string]string) {
	if v.Names == nil {
		v.Names = map[string]appname.Name{}
	}
	for _, p := range v.Installed {
		n := v.Names[p.Package]
		n.Package = p.Package
		catalogLanguages(&n, index, p.Package)
		n.Catalog, _ = catalogName(index, p.Package)
		n.GlobalAlias = aliases[p.Package]
		v.Names[p.Package] = n
	}
}
