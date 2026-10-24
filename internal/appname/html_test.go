package appname

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
)

func htmlFixture(t *testing.T, pkg, name string) string {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, 63, 59))); err != nil {
		t.Fatal(err)
	}
	return `<div class="app-item" data-package-name="` + pkg + `" data-app-name="` + name + `" data-is-enabled="false"><div><img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(b.Bytes()) + `"></div></div>`
}

func TestHTMLImportNormalizesIconsAndRejectsUnsafeData(t *testing.T) {
	valid := htmlFixture(t, "org.example.app", "名稱 &amp; 圖示")
	d, err := ParseHTML(strings.NewReader(`<script>fetch('https://example.invalid')</script>` + valid))
	if err != nil || len(d.Entries) != 1 || d.Entries[0].Name != "名稱 & 圖示" {
		t.Fatal(d, err)
	}
	c, err := png.DecodeConfig(bytes.NewReader(d.Entries[0].Icon))
	if err != nil || c.Width != 64 || c.Height != 64 {
		t.Fatal(c, err)
	}
	if err = ValidateImported(d); err != nil {
		t.Fatal(err)
	}
	missing, err := ParseHTML(strings.NewReader(htmlFixture(t, "org.example.app", "org.example.app")))
	if err != nil || missing.Entries[0].Name != "" {
		t.Fatal(missing, err)
	}
	for _, text := range []string{valid + valid, strings.Replace(valid, "data:image/png;base64,", "https://example.invalid/", 1), strings.TrimSuffix(valid, "</div>"), strings.Replace(valid, "org.example.app", "../bad", 1), valid + string([]byte{255}), strings.Repeat("x", ImportMaxBytes+1)} {
		if _, err := ParseHTML(strings.NewReader(text)); err == nil {
			t.Fatal("接受無效或過大 HTML")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ParseHTMLContext(ctx, strings.NewReader(valid)); err == nil {
		t.Fatal("忽略取消")
	}
}

func TestOptionalExternalHTMLExport(t *testing.T) {
	path := os.Getenv("GO_ADB_UI_IMPORT_HTML")
	if path == "" {
		t.Skip("未指定離線匯出檔")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d, err := ParseHTML(f)
	if err != nil {
		t.Fatal(err)
	}
	if err = ValidateImported(d); err != nil {
		t.Fatal(err)
	}
	missing := 0
	for _, e := range d.Entries {
		if e.Name == "" {
			missing++
		}
	}
	t.Logf("套件 %d，缺名 %d，全部圖示已解碼及正規化", len(d.Entries), missing)
}

func TestPlayMetadataRequiresMatchingAppPage(t *testing.T) {
	body := `<link rel="canonical" href="https://play.google.com/store/apps/details?id=org.example.app"><meta property="og:title" content="範例 - Apps on Google Play">`
	if name, err := playTitle(body, "org.example.app"); err != nil || name != "範例" {
		t.Fatal(name, err)
	}
	for _, b := range []string{`<title>Google Play</title>`, strings.Replace(body, "org.example.app", "org.example.other", 1), body + `<form id="captcha"></form>`} {
		if _, err := playTitle(b, "org.example.app"); err == nil {
			t.Fatal("採用非目標或驗證頁")
		}
	}
}
