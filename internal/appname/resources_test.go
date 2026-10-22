package appname

import "testing"

func TestResourceReferences(t *testing.T) {
	const base = "resource 0x7f010000 string/title\n () @string/alias\nresource 0x7f010001 string/alias\n () @0x7f010002\nresource 0x7f010002 string/value\n () \"Default\"\n"
	var g resourceGraph
	if err := g.add(base); err != nil {
		t.Fatal(err)
	}
	if err := g.add("resource 0x7f010002 string/value\n (zh-rTW) \"臺灣名稱\"\n (b+zh+Hant) \"繁體名稱\"\n (zh-rTW-v99) \"不可誤用\"\n"); err != nil {
		t.Fatal(err)
	}
	labels, err := g.labels("0x7f010000")
	if err != nil || labels[""] != "Default" || labels["zh-rTW"] != "臺灣名稱" || labels["b+zh+Hant"] != "繁體名稱" || labels["zh-rTW-v99"] != "" {
		t.Fatal(labels, err)
	}
	for _, dump := range []string{
		"resource 0x7f010000 string/title\n () @string/title\n",
		"resource 0x7f010000 string/title\n () @string/missing\n",
	} {
		var bad resourceGraph
		if err := bad.add(dump); err != nil {
			t.Fatal(err)
		}
		if _, err := bad.labels("0x7f010000"); err == nil {
			t.Fatal("unsafe reference accepted")
		}
	}
	if err := g.add("resource 0x7f010002 string/value\n (zh-rTW) \"衝突\"\n"); err == nil {
		t.Fatal("conflict accepted")
	}
	if err := g.add("resource 0x7f010099 string/value\n () \"wrong ID\"\n"); err == nil {
		t.Fatal("name identity conflict accepted")
	}
}
