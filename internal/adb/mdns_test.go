package adb

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
)

type mdnsRunner struct {
	commands []string
	fail     bool
}

func (r *mdnsRunner) Run(ctx context.Context, _ string, args []string, in io.Reader, limit int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cmd := strings.Join(args, " ")
	r.commands = append(r.commands, cmd)
	if in != nil || limit > 64<<10 {
		return nil, fmt.Errorf("不允許的探索操作")
	}
	if r.fail {
		return nil, fmt.Errorf("不支援 mDNS")
	}
	if cmd == "mdns check" {
		return []byte("mdns daemon version [Openscreen discovery 0.0.0]"), nil
	}
	if cmd == "mdns services" {
		return []byte("List of discovered mdns services\nphone _adb-tls-connect._tcp 192.168.1.2:5555\nphone _adb-tls-pairing._tcp 192.168.1.2:37000\n"), nil
	}
	return nil, fmt.Errorf("禁止連線或配對")
}

func TestMDNSReadOnlyAndKinds(t *testing.T) {
	r := &mdnsRunner{}
	services, err := New("fake", r).Discover(context.Background())
	if err != nil || len(services) != 2 || services[0].Kind == services[1].Kind || strings.Join(r.commands, ",") != "mdns check,mdns services" {
		t.Fatal(services, r.commands, err)
	}
	r.fail = true
	if _, err := New("fake", r).Discover(context.Background()); err == nil {
		t.Fatal("未處理不支援")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := New("fake", r).Discover(ctx); err == nil {
		t.Fatal("未處理取消")
	}
}

func TestMDNSEndpointValidation(t *testing.T) {
	s, err := ParseServices("a _adb-tls-connect._tcp host.local:5555\nb _adb-tls-pairing._tcp 127.0.0.1:0\nc _adb-tls-connect._tcp [::1]:5555\nc _adb-tls-connect._tcp [::1]:5555\n")
	if err != nil || len(s) != 1 || s[0].Endpoint != "[::1]:5555" {
		t.Fatal(s, err)
	}
	if _, err := ParseServices("unknown output"); err == nil {
		t.Fatal("未拒絕不支援輸出")
	}
}

func TestDisconnectRequiresExactNumericEndpoint(t *testing.T) {
	r := &mdnsRunner{}
	c := New("fake", r)
	for _, invalid := range []string{"", "all", "phone.local:5555", "192.0.2.1:0", "192.0.2.1:5555\nkill-server"} {
		if err := c.Disconnect(context.Background(), invalid); err == nil {
			t.Fatal("未拒絕未限定目標", invalid)
		}
	}
	if len(r.commands) != 0 {
		t.Fatal(r.commands)
	}
	if _, err := c.ResolveDisconnectEndpoint(context.Background(), "other._adb-tls-connect._tcp"); err == nil {
		t.Fatal("不同服務名稱不能作斷線目標")
	}
	endpoint, err := c.ResolveDisconnectEndpoint(context.Background(), "phone._adb-tls-connect._tcp")
	if err != nil || endpoint != "192.168.1.2:5555" {
		t.Fatal(endpoint, err)
	}
	if _, err := c.ResolveDisconnectEndpoint(context.Background(), "phone._adb-tls-pairing._tcp"); err == nil {
		t.Fatal("配對服務不能作斷線目標")
	}
	r.commands = nil
	// The fake refuses execution; even then only the pinned endpoint may be sent.
	_ = c.Disconnect(context.Background(), endpoint)
	if len(r.commands) != 1 || r.commands[0] != "disconnect 192.168.1.2:5555" {
		t.Fatal(r.commands)
	}
}

type disconnectFixture struct {
	serial, state, header, response string
	commands                        []string
}

func (f *disconnectFixture) Run(_ context.Context, _ string, args []string, _ io.Reader, _ int) ([]byte, error) {
	cmd := strings.Join(args, " ")
	f.commands = append(f.commands, cmd)
	if cmd == "devices -l" {
		return []byte(f.header + "\n" + f.serial + " " + f.state + " model:Fixture\n"), nil
	}
	if cmd == "disconnect "+f.serial {
		return []byte(f.response), nil
	}
	return nil, fmt.Errorf("禁止非固定目標命令：%s", cmd)
}
func TestDisconnectMDNSRequiresExactConnectedTransportAndResponse(t *testing.T) {
	serial := "adb-phone-123._adb-tls-connect._tcp"
	for _, tc := range []struct {
		name, state, header, response string
		success                       bool
		sends                         int
	}{
		{"connected", "device", "List of devices attached", "disconnected " + serial, true, 2},
		{"offline", "offline", "List of devices attached", "", false, 1},
		{"malformed", "device", "not a device list", "", false, 1},
		{"wrong response", "device", "List of devices attached", "disconnected 192.0.2.1:5555", false, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &disconnectFixture{serial: serial, state: tc.state, header: tc.header, response: tc.response}
			err := New("fake-only", f).Disconnect(context.Background(), serial)
			if (err == nil) != tc.success || len(f.commands) != tc.sends {
				t.Fatal(err, f.commands)
			}
		})
	}
	for _, invalid := range []string{"phone._adb-tls-pairing._tcp", "-phone._adb._tcp", "phone._adb._tcp\ndisconnect", "phone.local", "all", ""} {
		f := &disconnectFixture{}
		if err := New("fake-only", f).Disconnect(context.Background(), invalid); err == nil || len(f.commands) != 0 {
			t.Fatal(invalid, err, f.commands)
		}
	}
}
