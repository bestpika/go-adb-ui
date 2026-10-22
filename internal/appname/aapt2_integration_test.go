package appname

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
)

// All fixture inputs are authored here; no third-party APK, SDK or phone is used.
func TestRealAAPT2(t *testing.T) {
	tool := os.Getenv("GO_ADB_UI_AAPT2")
	if tool == "" {
		t.Skip("未指定 GO_ADB_UI_AAPT2，未執行實際工具測試")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	dir := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	run := func(args ...string) string {
		b, err := exec.CommandContext(ctx, tool, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("aapt2 %v: %s %v", args, b, err)
		}
		return string(b)
	}
	attrs := write("framework/res/values/attrs.xml", `<resources><attr name="label" format="reference|string"/><attr name="hasCode" format="boolean"/><attr name="versionCode" format="integer"/><public type="attr" name="label"/><public type="attr" name="hasCode"/><public type="attr" name="versionCode"/></resources>`)
	frameworkManifest := write("framework/AndroidManifest.xml", `<manifest package="android"/>`)
	ids := write("framework/ids.txt", "android:attr/label = 0x01010001\nandroid:attr/hasCode = 0x0101000c\nandroid:attr/versionCode = 0x0101021b\n")
	frameworkCompiled := filepath.Join(dir, "framework.zip")
	run("compile", attrs, "-o", frameworkCompiled)
	framework := filepath.Join(dir, "framework.apk")
	run("link", "-x", "--stable-ids", ids, "--no-compile-sdk-metadata", "--manifest", frameworkManifest, "-o", framework, frameworkCompiled)
	res := write("app/res/values/strings.xml", `<resources><string name="app_name">@string/name_alias</string><string name="name_alias">@string/name_value</string><string name="name_value">Fixture Game</string></resources>`)
	localized := write("app/res/values-zh-rTW/strings.xml", `<resources><string name="name_value">自製測試遊戲</string></resources>`)
	manifest := write("app/AndroidManifest.xml", `<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="org.test" android:versionCode="42"><application android:label="@string/app_name"/></manifest>`)
	compiled := filepath.Join(dir, "app.zip")
	run("compile", res, localized, "-o", compiled)
	base, split := filepath.Join(dir, "base.apk"), filepath.Join(dir, "split.apk")
	run("link", "-I", framework, "--no-compile-sdk-metadata", "--manifest", manifest, "--split", split+";zh-rTW", "-o", base, compiled)
	labels, err := (AAPT2{Path: tool}).Read(ctx, base, "org.test")
	if err != nil {
		t.Fatal(err)
	}
	id := LabelResource(run("dump", "xmltree", base, "--file", "AndroidManifest.xml"))
	if id == "" {
		t.Fatal("missing label resource")
	}
	if labels.Default != "Fixture Game" || labels.Preferred() == "自製測試遊戲" {
		t.Fatalf("base must not claim split name: %+v", labels)
	}
	r := &realAPKRunner{base: base, split: split}
	d := &device.Android{Client: adb.New("fake-adb-never-executed", r), Serial: "fixture"}
	d.Identity, err = d.ReadIdentity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	d.Identity.Session = "fixture-session"
	tmp := t.TempDir()
	n, err := (Fetcher{Tool: AAPT2{Path: tool}, Directory: tmp}).Lookup(ctx, d, "org.test")
	if err != nil || n.Local != "自製測試遊戲" || r.transfers != 2 {
		t.Fatalf("real AAPT2 fetch: %+v %v transfers=%d", n, err, r.transfers)
	}
	files, err := os.ReadDir(tmp)
	if err != nil || len(files) != 0 {
		t.Fatal("temporary APK retained", files, err)
	}
}

type realAPKRunner struct {
	nameRunner
	base, split string
}

func (r *realAPKRunner) Stream(_ context.Context, _ string, args []string, w io.Writer, max int64) error {
	p := r.split
	if strings.Contains(strings.Join(args, " "), "base.apk") {
		p = r.base
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	if int64(len(b)) > max {
		return fmt.Errorf("fixture transfer limit")
	}
	r.transfers++
	_, err = w.Write(b)
	return err
}
