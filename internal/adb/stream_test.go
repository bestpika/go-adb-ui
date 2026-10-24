package adb

import (
	"bytes"
	"testing"
)

func TestBoundedTransfer(t *testing.T) {
	var b bytes.Buffer
	w := boundWriter{target: &b, remaining: 3}
	if _, e := w.Write([]byte("ab")); e != nil {
		t.Fatal(e)
	}
	if _, e := w.Write([]byte("cd")); e == nil {
		t.Fatal("overflow accepted")
	}
	if b.String() != "ab" {
		t.Fatal("overflow written")
	}
	for _, p := range []string{"/data/app/pkg/base.apk", "/system/app/Store/base.apk"} {
		if !APKPath(p) {
			t.Fatal(p)
		}
	}
	for _, p := range []string{"/data/app/../secret.apk", "relative.apk", "/sdcard/untrusted.apk", "/data/app/a.apk\nwhoami"} {
		if APKPath(p) {
			t.Fatal(p)
		}
	}
}
