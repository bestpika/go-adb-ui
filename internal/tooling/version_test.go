package tooling

import (
	"context"
	"fmt"
	"io"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

type streamVersionRunner struct {
	output adb.Output
	err    error
	calls  int
}

func (r *streamVersionRunner) Run(context.Context, string, []string, io.Reader, int) ([]byte, error) {
	return nil, fmt.Errorf("不得退回一般輸出")
}
func (r *streamVersionRunner) RunOutput(_ context.Context, _ string, args []string, in io.Reader, limit int) (adb.Output, error) {
	r.calls++
	if len(args) != 1 || args[0] != "version" || in != nil || limit != 4096 {
		return adb.Output{}, fmt.Errorf("非唯讀版本查詢")
	}
	return r.output, r.err
}
func TestRemovedVersionProbeNeverExecutes(t *testing.T) {
	r := &streamVersionRunner{}
	if _, _, err := Version(context.Background(), "fake", "aapt2", r); err == nil || r.calls != 0 {
		t.Fatal("退役工具仍執行", err, r.calls)
	}
}

func TestADBVersionRequiresOneExactVersionRecord(t *testing.T) {
	text := "Android Debug Bridge version 1.0.41\r\nVersion 37.0.1-12345\r\nInstalled as C:\\private\\adb.exe\r\n"
	for _, mode := range []string{"stdout", "stderr", "duplicate", "missing", "failure"} {
		t.Run(mode, func(t *testing.T) {
			r := &streamVersionRunner{output: adb.Output{Stdout: []byte(text)}}
			switch mode {
			case "stderr":
				r.output = adb.Output{Stderr: []byte(text)}
			case "duplicate":
				r.output.Stderr = []byte("Version 37.0.2-12346")
			case "missing":
				r.output.Stdout = []byte("Android Debug Bridge version 1.0.41")
			case "failure":
				r.err = fmt.Errorf("fixture failure")
			}
			version, build, err := Version(context.Background(), "fake", "adb", r)
			valid := mode == "stdout" || mode == "stderr"
			if (err == nil) != valid || (valid && (build != "37.0.1" || version != "Android Debug Bridge · 37.0.1")) {
				t.Fatal(version, build, err)
			}
		})
	}
}
