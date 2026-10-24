package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/appname"
	"github.com/bestpika/go-adb-ui/internal/catalog"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func testNameHTML(t *testing.T) []byte {
	t.Helper()
	var icon bytes.Buffer
	if err := png.Encode(&icon, image.NewNRGBA(image.Rect(0, 0, 63, 59))); err != nil {
		t.Fatal(err)
	}
	return []byte(`<div class="app-item" data-package-name="org.example.game" data-app-name="匯入 &amp; 名稱" data-is-enabled="false"><div><img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(icon.Bytes()) + `"></div></div>`)
}

func TestNameImportPreviewCancelPersistenceAndAliasProtection(t *testing.T) {
	dir := t.TempDir()
	a, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	file := filepath.Join(dir, "list.html")
	if err = os.WriteFile(file, testNameHTML(t), 0600); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.features.Catalog.Aliases["org.example.game"] = "我的名字"
	err = a.db.Put(a.ctx, "catalog", "all", a.features.Catalog)
	a.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	prepare := func() string {
		if err := a.prepareNameImport(Command{Kind: "prepare-name-import", Text: file}); err != nil {
			t.Fatal(err)
		}
		waitFeature(t, a, func() bool { return a.features.Confirmation != nil })
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.features.ImportCount != 0 || len(a.features.Confirmation.ImportPreview) != 1 {
			t.Fatal("預覽不應保存")
		}
		s := a.featureSnapshotLocked()
		s.Confirmation.ImportPreview[0].Icon[0] = 0
		if a.features.proof.Imported.Entries[0].Icon[0] == 0 {
			t.Fatal("預覽圖示共用可變記憶體")
		}
		return a.features.Confirmation.Token
	}
	token := prepare()
	if err := a.confirmFeature(Command{Text: token, Confirmed: false}); err == nil {
		t.Fatal("取消仍匯入")
	}
	token = prepare()
	if err := a.confirmFeature(Command{Text: token, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	if err := a.confirmFeature(Command{Text: token, Confirmed: true}); err == nil {
		t.Fatal("重複確認")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	a, err = Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	v := View{Installed: []device.Installed{{Package: "org.example.game"}}}
	decorateNames(&v, a.catalogIndexLocked(), a.features.Catalog.Aliases)
	a.decorateImportedLocked(&v)
	if a.features.ImportCount != 1 || v.Names["org.example.game"].Choice("").Text != "我的名字" || len(v.Names["org.example.game"].Icon) == 0 {
		t.Fatal(v.Names)
	}
	if v.Names["org.example.game"].Imported != "匯入 & 名稱" {
		t.Fatal(v.Names)
	}
}

type nameExportRunner struct {
	base  *lifecycleRunner
	html  []byte
	reads int
}

type cancelNameExportRunner struct {
	base           *lifecycleRunner
	started, ended chan struct{}
}

func (r *cancelNameExportRunner) Run(ctx context.Context, exe string, args []string, in io.Reader, limit int) ([]byte, error) {
	if len(args) == 5 && args[2] == "exec-out" {
		close(r.started)
		<-ctx.Done()
		close(r.ended)
		return nil, ctx.Err()
	}
	return r.base.Run(ctx, exe, args, in, limit)
}
func TestNameImportCancelStopsReadAndCannotRevivePreview(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	r := &cancelNameExportRunner{base: newLifecycleRunner(), started: make(chan struct{}), ended: make(chan struct{})}
	a.mu.Lock()
	a.client = adb.New("fake-only", r)
	a.views["one"] = View{Serial: "one", State: "device"}
	a.mu.Unlock()
	if err = a.openDevice("one"); err != nil {
		t.Fatal(err)
	}
	waitView(t, a, "one", func(v View) bool { return !v.InstalledAt.IsZero() })
	if err = a.prepareNameImport(Command{Kind: "prepare-device-name-import", Serial: "one", Text: "/sdcard/Download/apps.html"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.started:
	case <-time.After(3 * time.Second):
		t.Fatal("未開始讀取")
	}
	if _, err = a.featureCommand(Command{Kind: "cancel-feature"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.ended:
	case <-time.After(3 * time.Second):
		t.Fatal("取消未中斷取檔")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.features.ImportBusy || a.features.Confirmation != nil || a.features.ImportCount != 0 || a.features.preparing != "" {
		t.Fatal("已取消預覽復活或保存")
	}
}

func (r *nameExportRunner) Run(ctx context.Context, exe string, args []string, in io.Reader, limit int) ([]byte, error) {
	if len(args) == 5 && args[2] == "exec-out" {
		r.reads++
		return bytes.Clone(r.html), nil
	}
	return r.base.Run(ctx, exe, args, in, limit)
}
func TestDeviceNameImportRejectsChangedConnection(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	r := &nameExportRunner{base: newLifecycleRunner(), html: testNameHTML(t)}
	a.mu.Lock()
	a.client = adb.New("fake-only", r)
	a.views["one"] = View{Serial: "one", State: "device"}
	a.mu.Unlock()
	if err = a.openDevice("one"); err != nil {
		t.Fatal(err)
	}
	waitView(t, a, "one", func(v View) bool { return !v.InstalledAt.IsZero() })
	if err = a.prepareNameImport(Command{Kind: "prepare-device-name-import", Serial: "one", Text: "/sdcard/Download/list.html"}); err != nil {
		t.Fatal(err)
	}
	waitFeature(t, a, func() bool { return a.features.Confirmation != nil })
	a.mu.Lock()
	token := a.features.Confirmation.Token
	v := a.views["one"]
	v.Connection = "changed"
	a.views["one"] = v
	a.mu.Unlock()
	if err = a.confirmFeature(Command{Text: token, Confirmed: true}); err == nil {
		t.Fatal("換連線仍保存")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.features.ImportCount != 0 || r.reads != 1 {
		t.Fatal(a.features.ImportCount, r.reads)
	}
}

func TestLegacyAPKCacheCleanupPreservesNamesAndEvidence(t *testing.T) {
	dir := t.TempDir()
	a, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.db.Put(a.ctx, "app_name", "legacy", appname.Name{Package: "org.example.game", Local: "舊名稱", Icon: []byte{1, 2, 3}}); err != nil {
		t.Fatal(err)
	}
	if err = a.db.Put(a.ctx, "audit", "keep", map[string]string{"value": "evidence"}); err != nil {
		t.Fatal(err)
	}
	a.Close()
	a, err = Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rows, err := a.db.NameRecords(a.ctx)
	if err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	var kept map[string]string
	if err = a.db.Get(a.ctx, "audit", "keep", &kept); err != nil || kept["value"] != "evidence" {
		t.Fatal(kept, err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.catalogIndexLocked()[catalog.Key("org.example.game", "und")].Name != "舊名稱" {
		t.Fatal(a.features.Catalog)
	}
}
