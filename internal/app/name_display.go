package app

import (
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/catalog"
)

func (a *Application) nameChoiceLocked(v View, pkg string) appname.Choice {
	n := v.Names[pkg]
	n.Package = pkg
	index := map[string]catalog.Entry{}
	for _, e := range a.features.Catalog.Entries {
		if e.ID == pkg {
			index[catalog.Key(e.ID, e.Locale)] = e
		}
	}
	catalogLanguages(&n, index, pkg)
	n.GlobalAlias = a.features.Catalog.Aliases[pkg]
	return n.Choice("")
}
