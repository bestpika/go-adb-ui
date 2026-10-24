package adb

import (
	"context"
	"io"
	"reflect"
	"testing"
	"time"
)

type exportRunner struct {
	args     []string
	limit    int
	deadline bool
}

func (r *exportRunner) Run(ctx context.Context, _ string, args []string, _ io.Reader, limit int) ([]byte, error) {
	r.args = args
	r.limit = limit
	_, r.deadline = ctx.Deadline()
	return []byte("<html></html>"), nil
}
func TestExportHTMLPinsUserAndQuotesPath(t *testing.T) {
	r := new(exportRunner)
	c := New("fake", r)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	file := "/sdcard/Download/a';echo bad.html"
	if _, err := c.ReadExportHTML(ctx, "serial", 10, file); err != nil {
		t.Fatal(err)
	}
	q, _ := Quote("/storage/emulated/10/Download/a';echo bad.html")
	if !reflect.DeepEqual(r.args, []string{"-s", "serial", "exec-out", "cat", q}) || r.limit != 32<<20 || !r.deadline {
		t.Fatal(r)
	}
	for _, p := range []string{"relative.html", "/sdcard/../private.html", "/data/data/a.html", "/storage/emulated/0/a.html", "/sdcard/a.html\n", "/sdcard/a.apk"} {
		r.args = nil
		if _, err := c.ReadExportHTML(ctx, "serial", 10, p); err == nil || r.args != nil {
			t.Fatal(p, err, r.args)
		}
	}
}
