package appname

type Choice struct {
	Text, Original, Locale, Source string
	Aliased                        bool
}

// Imported names have unknown locale; never relabel them as Chinese or English.
func (n Name) Choice(alias string) Choice {
	var c Choice
	for _, v := range []Choice{
		{Text: n.Imported, Locale: "und", Source: "HTML 匯入"},
		{Text: n.CatalogTW, Locale: "zh-TW", Source: "catalog"},
		{Text: n.CatalogEN, Locale: "en", Source: "catalog"},
		{Text: n.CatalogPlain, Locale: "und", Source: "catalog"},
		{Text: n.Play, Locale: "zh-TW", Source: "Play"},
	} {
		if v.Text != "" && v.Text != n.Package {
			c = v
			break
		}
	}
	c.Original = c.Text
	if alias == "" {
		alias = n.GlobalAlias
	}
	if alias != "" {
		c.Text, c.Source, c.Aliased = alias, "alias", true
		return c
	}
	if c.Text == "" {
		c.Text = n.Package
	}
	return c
}
