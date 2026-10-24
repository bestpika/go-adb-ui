package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

type endpointRunner struct{ calls atomic.Int32 }

func (r *endpointRunner) Run(_ context.Context, _ string, args []string, _ io.Reader, _ int) ([]byte, error) {
	r.calls.Add(1)
	if len(args) == 2 && args[0] == "connect" && args[1] == "192.0.2.1:5555" {
		return []byte("connected to 192.0.2.1:5555"), nil
	}
	return nil, fmt.Errorf("非預期 ADB 呼叫")
}

func TestEndpointsAreLocalOnlyAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	a, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	r := &endpointRunner{}
	a.client = adb.New("fake", r)
	for _, endpoint := range []string{"192.0.2.1:5555", "[2001:db8::1]:4321"} {
		if err = a.command(Command{Kind: "save-endpoint", Text: endpoint}); err != nil {
			t.Fatal(err)
		}
	}
	a.resumeSelected()
	if r.calls.Load() != 0 {
		t.Fatal("儲存或重連器自行連線")
	}
	if err = a.command(Command{Kind: "save-endpoint", Text: "192.0.2.1:5555 123456"}); err == nil {
		t.Fatal("接受配對碼")
	}
	a.Close()
	a, err = Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.client = adb.New("fake", r)
	if len(a.settings.WiFiEndpoints) != 2 {
		t.Fatal(a.settings.WiFiEndpoints)
	}
	a.resumeSelected()
	if r.calls.Load() != 0 {
		t.Fatal("重開自行連線")
	}
	if err = a.command(Command{Kind: "connect", Text: "192.0.2.1:5555"}); err != nil {
		t.Fatal(err)
	}
	if r.calls.Load() != 1 {
		t.Fatal(r.calls.Load())
	}
	if err = a.command(Command{Kind: "forget-endpoint", Text: "192.0.2.1:5555"}); err != nil {
		t.Fatal(err)
	}
	if r.calls.Load() != 1 || len(a.settings.WiFiEndpoints) != 1 {
		t.Fatal("移除發送斷線命令")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	if strings.Contains(string(b), "123456") {
		t.Fatal("保存配對碼")
	}
}

func TestEndpointsSaveFailureAndSmoke(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	r := &endpointRunner{}
	a.client = adb.New("fake", r)
	if err = a.command(Command{Kind: "save-endpoint", Text: "192.0.2.1:5555"}); err == nil {
		t.Fatal("隔離門禁無效")
	}
	if len(a.settings.WiFiEndpoints) != 0 || r.calls.Load() != 0 {
		t.Fatal("隔離仍操作")
	}
	path := filepath.Join(a.directory, "settings.json")
	if err = os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err = a.rememberEndpoint("192.0.2.1:5555", true); err == nil {
		t.Fatal("未回報保存失敗")
	}
	if len(a.settings.WiFiEndpoints) != 0 {
		t.Fatal("保存失敗仍修改記憶")
	}
}
