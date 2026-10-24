package app

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
)

type wirelessRunner struct {
	ruleRunner
	sdk, path string
	tcpip     int
	fail      bool
}

func (f *wirelessRunner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	cmd := args[len(args)-1]
	if strings.Contains(cmd, "'ro.build.version.sdk'") {
		return []byte(f.sdk), nil
	}
	if cmd == "get-devpath" {
		return []byte(f.path), nil
	}
	if len(args) == 4 && args[2] == "tcpip" {
		if args[0] != "-s" || args[1] != "fake-usb" || args[3] != "5555" {
			return nil, fmt.Errorf("wrong bound target: %v", args)
		}
		f.tcpip++
		if f.fail {
			return nil, context.DeadlineExceeded
		}
		return []byte("restarting in TCP mode port: 5555"), nil
	}
	return f.ruleRunner.Run(ctx, path, args, in, limit)
}

func TestWirelessExplicitUSBConfirmation(t *testing.T) {
	for _, tc := range []string{"success", "timeout", "android11", "android7", "wifi", "expired", "no_consent", "changed_usb", "power"} {
		t.Run(tc, func(t *testing.T) {
			a, err := Open(t.TempDir(), true)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			f := &wirelessRunner{sdk: "29", path: "usb:fake-port", fail: tc == "timeout"}
			if tc == "android11" {
				f.sdk = "30"
			}
			if tc == "android7" {
				f.sdk = "25"
			}
			if tc == "wifi" {
				f.path = "192.0.2.1:5555"
			}
			d := &device.Android{Serial: "fake-usb", Client: adb.New("fake-only", f)}
			d.Identity, err = d.ReadIdentity(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			d.Identity.Session = "session"
			ctx, cancel := context.WithCancel(a.ctx)
			defer cancel()
			a.workers[d.Serial] = worker{ctx: ctx, cancel: cancel, android: d, auto: newAutoRuntime()}
			a.views[d.Serial] = View{Serial: d.Serial, Identity: d.Identity, Selected: true}
			if a.prepareWireless(Command{Serial: d.Serial, Text: "1"}) == nil {
				t.Fatal("invalid port")
			}
			err = a.prepareWireless(Command{Serial: d.Serial, Text: "5555"})
			if f.tcpip != 0 {
				t.Fatal("preparation sent tcpip")
			}
			if tc == "android11" || tc == "android7" || tc == "wifi" {
				if err == nil {
					t.Fatal("unsafe transport")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			token := a.wirelessConfirmation.Token
			if tc == "expired" {
				a.wirelessConfirmation.Expires = time.Now().Add(-time.Second)
			}
			if tc == "changed_usb" {
				f.path = "usb:other-port"
			}
			if tc == "power" {
				a.PowerEvent(4)
			}
			err = a.confirmWireless(Command{Text: token, Confirmed: tc != "no_consent"})
			want := 0
			if tc == "success" || tc == "timeout" {
				want = 1
			}
			if f.tcpip != want {
				t.Fatalf("sent=%d err=%v", f.tcpip, err)
			}
			if (tc == "success") != (err == nil) {
				t.Fatal("wrong result", err)
			}
			if want == 1 && (ctx.Err() == nil || a.views[d.Serial].Selected) {
				t.Fatal("old connection survived")
			}
			if a.confirmWireless(Command{Text: token, Confirmed: true}) == nil || f.tcpip != want {
				t.Fatal("confirmation reused")
			}
			if want == 1 {
				events, e := a.db.Events(a.ctx, d.Identity.ID, 10)
				if e != nil || len(events) != 1 || events[0].Kind != "tcpip" || events[0].Result == "prepared" {
					t.Fatal(events, e)
				}
			}
		})
	}
}
