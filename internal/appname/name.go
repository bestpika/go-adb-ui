package appname

import (
	"context"
	"time"
)

type Cache interface {
	Get(context.Context, string, string, any) error
	Put(context.Context, string, string, any) error
}

// Name contains display data only, never evidence authorizing device changes.
type Name struct {
	Labels                                                  map[string]string // Only read when migrating legacy text into the catalog.
	Catalog, GlobalAlias                                    string
	CatalogTW, CatalogEN, CatalogPlain, AliasTW, AliasEN    string
	Icon                                                    []byte
	Package, Local, Imported, Play, Source, Detail, Install string
	At, Until                                               time.Time
	Failures                                                int
}

func (n Name) Display(alias string) string { return n.Choice(alias).Text }
