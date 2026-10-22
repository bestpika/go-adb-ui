package appname

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
)

type nameRunner struct {
	splitVersion string
	transfers    int
	limit        bool
}

func (r *nameRunner) Run(_ context.Context, path string, args []string, _ io.Reader, _ int) ([]byte, error) {
	s := strings.Join(args, " ")
	if path == "aapt2" {
		if strings.Contains(s, "badging") {
			v := "42"
			if strings.Contains(s, "001.apk") && r.splitVersion != "" {
				v = r.splitVersion
			}
			return []byte("package: name='org.test' versionCode='" + v + "'\napplication-label:'Game'\n"), nil
		}
		if strings.Contains(s, "xmltree") {
			return []byte("E: manifest\n  E: application (line=1)\n    A: android:label(0x01010001)=@0x7f010001\n"), nil
		}
		if strings.Contains(s, "001.apk") {
			return []byte("resource 0x7f010001 string/title\n  (zh-rTW) \"遊戲名稱\"\n"), nil
		}
		return []byte("resource 0x7f010001 string/title\n  () \"Game\"\n"), nil
	}
	for command, out := range map[string]string{
		"sys.boot_completed": "1", "ro.serialno": "name-test-device", "boot_id": "12345678-1234-1234-1234-123456789012", "get-current-user": "0",
		"dumpsys' 'package": "Package [org.test] (123):\n userId=10001\n codePath=/data/app/example\n firstInstallTime=2026-01-01\n flags=[ HAS_CODE ]\n User 0: installed=true hidden=false suspended=false enabled=0\n",
		"pm' 'path":         "package:/data/app/example/split_config.zh.apk\npackage:/data/app/example/base.apk\n",
	} {
		if strings.Contains(s, command) {
			return []byte(out), nil
		}
	}
	return nil, fmt.Errorf("unexpected command %s", s)
}
func (r *nameRunner) Stream(_ context.Context, _ string, _ []string, w io.Writer, max int64) error {
	r.transfers++
	if r.limit {
		return fmt.Errorf("transfer limit")
	}
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	f, _ := z.Create("AndroidManifest.xml")
	_, _ = f.Write([]byte("fixture"))
	_ = z.Close()
	if int64(b.Len()) > max {
		return fmt.Errorf("transfer limit")
	}
	_, e := w.Write(b.Bytes())
	return e
}
func TestFetchSplitAndCleanup(t *testing.T) {
	for _, tc := range []struct {
		name, version    string
		limit, wantError bool
	}{{name: "split"}, {name: "different version", version: "43", wantError: true}, {name: "transfer failure", limit: true, wantError: true}} {
		t.Run(tc.name, func(t *testing.T) {
			r := &nameRunner{splitVersion: tc.version, limit: tc.limit}
			a := &device.Android{Client: adb.New("adb", r), Serial: "fake"}
			id, e := a.ReadIdentity(context.Background())
			if e != nil {
				t.Fatal(e)
			}
			id.Session = "fake-session"
			a.Identity = id
			dir := t.TempDir()
			f := Fetcher{Tool: AAPT2{Path: "aapt2", Runner: r}, Directory: dir}
			n, e := f.Lookup(context.Background(), a, "org.test")
			if (e != nil) != tc.wantError {
				t.Fatal(n, e)
			}
			if !tc.wantError && (n.Local != "遊戲名稱" || r.transfers != 2) {
				t.Fatal(n, r.transfers)
			}
			entries, e := os.ReadDir(dir)
			if e != nil || len(entries) != 0 {
				t.Fatal("temporary APK retained", entries, e)
			}
		})
	}
}
func TestPathsAndManifestLabel(t *testing.T) {
	for _, s := range []string{"package:/data/app/a/base.apk\npackage:/data/app/a/base.apk", "package:/sdcard/a.apk", "package:/data/app/a/split.apk\npackage:/data/app/a/other.apk"} {
		if _, e := ParsePaths(s); e == nil {
			t.Fatal(s)
		}
	}
	tree := "E: manifest\n  E: application (line=1)\n    A: android:label(0x01010001)=@0x7f010001\n    E: activity (line=2)\n      A: android:label(0x01010001)=@0x7f010002\n"
	if LabelResource(tree) != "0x7f010001" {
		t.Fatal("wrong resource")
	}
	n := Name{Package: "org.test", Local: "Game", Play: "商店名稱"}
	if n.Display("") != "Game" || n.Display("別名") != "別名" {
		t.Fatal(n)
	}
}
