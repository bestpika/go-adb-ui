package appname

import (
	"context"
	"io"
	"testing"
)

func TestLabels(t *testing.T) {
	v, e := ParseBadging("package: name='org.test.game' versionCode='42' versionName='x'\napplication-label:'Game'\napplication-label-zh-TW:'測試遊戲'\n")
	if e != nil || v.Preferred() != "測試遊戲" || v.Version != "42" {
		t.Fatal(v, e)
	}
	if _, e = ParseBadging("application-label:'hello'"); e == nil {
		t.Fatal("缺套件仍接受")
	}
	v.Localized = nil
	if v.Preferred() != "Game" {
		t.Fatal(v)
	}
}
func TestSplitReference(t *testing.T) {
	s := "resource 0x7f010001 string/name\n (zh-rTW) \"正確\"\nresource 0x7f010002 string/other\n (zh-rTW) \"錯誤\"\n"
	v := SplitLabels(s, "0x7f010001")
	if v["zh-rTW"] != "正確" || len(v) != 1 {
		t.Fatal(v)
	}
}
func TestPlayTitle(t *testing.T) {
	s := `<script type="application/ld+json">{"@type":"SoftwareApplication","name":"遊戲"}</script>`
	v, e := PlayTitle(s)
	if e != nil || v != "遊戲" {
		t.Fatal(v, e)
	}
	if _, e = PlayTitle(`<title>不可當成可靠名稱</title>`); e == nil {
		t.Fatal("錯誤來源")
	}
}

type noRun struct{}

func (noRun) Run(context.Context, string, []string, io.Reader, int) ([]byte, error) {
	panic("不應執行")
}
func TestMissingAPK(t *testing.T) {
	_, e := (AAPT2{Runner: noRun{}}).Read(context.Background(), "does-not-exist.apk", "org.test")
	if e == nil {
		t.Fatal("檔案不存在")
	}
}
func TestPlayNoConsent(t *testing.T) {
	p := &Play{}
	if _, e := p.Lookup(context.Background(), "org.test"); e == nil {
		t.Fatal("未同意仍查詢")
	}
}
