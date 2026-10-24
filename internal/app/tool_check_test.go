package app

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

func TestToolCheckUsesDraftWithoutSavingOrChangingClient(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	client, settings := a.client, a.settings
	path := filepath.Join(t.TempDir(), "尚未保存.exe")
	gate := make(chan struct{})
	a.toolProbe = func(ctx context.Context, p, kind string) (string, error) {
		if p != path || kind != "adb" {
			return "", fmt.Errorf("未使用草稿")
		}
		select {
		case <-gate:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		return "Android Debug Bridge · 37.0.1", nil
	}
	if err = a.checkTool("adb", path); err != nil {
		t.Fatal(err)
	}
	if err = a.checkTool("adb", path); err == nil {
		t.Fatal("重複偵測")
	}
	close(gate)
	s := awaitLifecycle(t, a, "版本偵測", func(s Snapshot) bool { return s.ToolChecks["adb"].Status == "ready" })
	if s.ToolChecks["adb"].Path != path || s.ToolChecks["adb"].Version == "" {
		t.Fatal(s.ToolChecks)
	}
	a.mu.Lock()
	unchanged := a.client == client && a.settings.ADB == settings.ADB && len(a.workers) == 0
	a.mu.Unlock()
	if !unchanged {
		t.Fatal("偵測修改設定或連線")
	}
	s.ToolChecks["adb"] = ToolCheck{Status: "changed"}
	a.mu.Lock()
	status := a.toolChecks["adb"].Status
	a.mu.Unlock()
	if status != "ready" {
		t.Fatal("快照共用可變 map")
	}
	for _, p := range []string{"", "relative.exe", t.TempDir(), filepath.Join(t.TempDir(), "missing.exe")} {
		if _, err = probeTool(context.Background(), p, "adb"); err == nil {
			t.Fatal(p)
		}
	}
}

type serviceRunner struct {
	calls   atomic.Int32
	gate    chan struct{}
	entered chan struct{}
}

func TestToolCheckClosingCanRetryWithoutStaleSuccess(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	gate := make(chan struct{})
	a.toolProbe = func(context.Context, string, string) (string, error) { <-gate; return "fixture", nil }
	if err = a.checkTool("adb", "fixture"); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.closing = &ClosingState{Phase: "blocked"}
	a.mu.Unlock()
	close(gate)
	s := awaitLifecycle(t, a, "取消偵測", func(s Snapshot) bool { return s.ToolChecks["adb"].Status == "canceled" })
	if s.ToolChecks["adb"].Version != "" {
		t.Fatal("關閉中的結果冒稱可用")
	}
	a.mu.Lock()
	a.closing = nil
	a.mu.Unlock()
	if err = a.checkTool("adb", "fixture"); err != nil {
		t.Fatal("返回後無法重試", err)
	}
	awaitLifecycle(t, a, "重新偵測", func(s Snapshot) bool { return s.ToolChecks["adb"].Status == "ready" })
}

func (r *serviceRunner) Run(ctx context.Context, _ string, args []string, _ io.Reader, _ int) ([]byte, error) {
	if len(args) != 2 || args[0] != "connect" || args[1] != "192.0.2.1:5555" {
		return nil, fmt.Errorf("非選定端點連線")
	}
	r.calls.Add(1)
	select {
	case r.entered <- struct{}{}:
	default:
	}
	select {
	case <-r.gate:
		return []byte("connected to 192.0.2.1:5555"), nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func TestConnectServicePinsCandidateAndClientAndNeverPairs(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	r := &serviceRunner{gate: make(chan struct{}), entered: make(chan struct{}, 1)}
	a.client = adb.New("fake-only", r)
	a.discoveryClient = a.client
	a.discovery = Discovery{ID: "one", Status: "complete", Services: []adb.Service{{Name: "phone", Kind: "connect", Endpoint: "192.0.2.1:5555"}, {Name: "phone", Kind: "pair", Endpoint: "192.0.2.1:37000"}}}
	for _, bad := range []Command{{RequestID: "old", Package: "phone", Text: "192.0.2.1:5555"}, {RequestID: "one", Package: "phone", Text: "192.0.2.1:37000"}, {RequestID: "one", Package: "other", Text: "192.0.2.1:5555"}} {
		if err = a.connectService(bad); err == nil {
			t.Fatal("錯誤候選獲准", bad)
		}
	}
	c := Command{RequestID: "one", Package: "phone", Text: "192.0.2.1:5555"}
	if err = a.connectService(c); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("未連線")
	}
	if err = a.connectService(c); err == nil {
		t.Fatal("重複送出")
	}
	close(r.gate)
	s := awaitLifecycle(t, a, "連線完成", func(s Snapshot) bool { return !s.Discovery.Connecting && s.Discovery.ConnectDetail != "" })
	if r.calls.Load() != 1 || s.Discovery.ConnectEndpoint != c.Text {
		t.Fatal(s.Discovery, r.calls.Load())
	}
	a.mu.Lock()
	a.client = adb.New("changed", r)
	a.mu.Unlock()
	if err = a.connectService(c); err == nil {
		t.Fatal("沿用已換工具的候選")
	}
}

func TestConnectServiceClosingCancelsAndInvalidatesCandidate(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	r := &serviceRunner{gate: make(chan struct{}), entered: make(chan struct{}, 1)}
	a.client = adb.New("fake-only", r)
	a.discoveryClient = a.client
	a.discovery = Discovery{ID: "one", Status: "complete", Services: []adb.Service{{Name: "phone", Kind: "connect", Endpoint: "192.0.2.1:5555"}}}
	c := Command{RequestID: "one", Package: "phone", Text: "192.0.2.1:5555"}
	if err = a.connectService(c); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("未連線")
	}
	a.mu.Lock()
	a.closing = &ClosingState{Phase: "blocked"}
	a.serviceConnectCancel()
	a.mu.Unlock()
	s := awaitLifecycle(t, a, "取消連線", func(s Snapshot) bool { return s.Discovery.Status == "stale" && !s.Discovery.Connecting })
	if len(s.Discovery.Services) != 0 {
		t.Fatal(s.Discovery)
	}
	a.mu.Lock()
	a.closing = nil
	a.mu.Unlock()
	if err = a.connectService(c); err == nil {
		t.Fatal("返回後沿用已撤銷候選")
	}
}
