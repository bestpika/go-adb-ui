package app

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

type catalogRunner struct {
	mu             sync.Mutex
	commands       []string
	failDisconnect bool
	mdns           string
}

func (f *catalogRunner) Run(ctx context.Context, _ string, args []string, _ io.Reader, _ int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cmd := strings.Join(args, " ")
	f.mu.Lock()
	f.commands = append(f.commands, cmd)
	fail := f.failDisconnect
	f.mu.Unlock()
	if f.mdns != "" {
		switch cmd {
		case "devices -l":
			return []byte("List of devices attached\n" + f.mdns + " device model:Fixture\n"), nil
		case "mdns check":
			return []byte("mdns daemon version [Openscreen discovery]"), nil
		case "mdns services":
			return []byte("List of discovered mdns services\nphone _adb-tls-connect._tcp 192.0.2.1:5555\n"), nil
		}
		if len(args) > 1 && args[0] == "-s" && args[1] != f.mdns {
			return nil, fmt.Errorf("指定連線不存在")
		}
	}
	if len(args) == 2 && args[0] == "disconnect" {
		if fail {
			return nil, fmt.Errorf("測試斷線失敗")
		}
		return []byte("disconnected " + args[1]), nil
	}
	last := args[len(args)-1]
	if strings.Contains(last, "'list' 'packages'") {
		if strings.Contains(last, "'-d'") {
			return nil, nil
		}
		var b strings.Builder
		limit := 160
		if strings.Contains(last, "'-s'") {
			limit = 1
		}
		for i := 0; i < limit; i++ {
			fmt.Fprintf(&b, "package:org.example.app%d uid:%d\n", i, 10000+i)
		}
		return []byte(b.String()), nil
	}
	return (&ruleRunner{}).Run(ctx, "", args, nil, 0)
}

func waitView(t *testing.T, a *Application, serial string, predicate func(View) bool) View {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		a.mu.Lock()
		v := a.views[serial]
		a.mu.Unlock()
		if predicate(v) {
			return v
		}
		time.Sleep(5 * time.Millisecond)
	}
	a.mu.Lock()
	v := a.views[serial]
	a.mu.Unlock()
	t.Fatalf("裝置狀態逾時：%+v", v)
	return View{}
}

func TestBrowsingIndependentCatalogAndReliableDeduplication(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	f := &catalogRunner{}
	a.mu.Lock()
	a.client = adb.New("fake-never-executed", f)
	a.views["usb"] = View{Serial: "usb", State: "device"}
	a.views["192.0.2.1:5555"] = View{Serial: "192.0.2.1:5555", State: "device"}
	a.mu.Unlock()
	if err := a.openDevice("usb"); err != nil {
		t.Fatal(err)
	}
	v := waitView(t, a, "usb", func(v View) bool { return !v.InstalledAt.IsZero() })
	if len(v.Installed) != 160 || len(v.SystemPackages) != 1 || v.Selected || v.Identity.Session == "" {
		t.Fatal("瀏覽必須取得完整清單但不監測", v)
	}
	if err := a.openDevice("192.0.2.1:5555"); err != nil {
		t.Fatal(err)
	}
	alias := waitView(t, a, "192.0.2.1:5555", func(v View) bool { return v.AliasOf != "" })
	a.mu.Lock()
	workers, browsers := len(a.workers), len(a.browsers)
	a.mu.Unlock()
	if alias.Opened || alias.AliasOf != "usb" || workers != 0 || browsers != 1 {
		t.Fatal("可靠同機不應重複開啟", alias, workers, browsers)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, cmd := range f.commands {
		if strings.Contains(cmd, "meminfo") || strings.HasPrefix(cmd, "connect ") || strings.HasPrefix(cmd, "pair ") {
			t.Fatal("瀏覽發出未授權操作", cmd)
		}
	}
}

func TestTabCloseRequiresConfirmationAndDisconnectsOnlyPinnedEndpoint(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprint(fail), func(t *testing.T) {
			a, err := Open(t.TempDir(), true)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			serial := "192.0.2.1:5555"
			f := &catalogRunner{failDisconnect: fail}
			a.mu.Lock()
			a.client = adb.New("fake", f)
			a.views[serial] = View{Serial: serial, State: "device"}
			a.mu.Unlock()
			if err := a.openDevice(serial); err != nil {
				t.Fatal(err)
			}
			waitView(t, a, serial, func(v View) bool { return !v.InstalledAt.IsZero() })
			if err := a.prepareTabClose(serial); err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			proof := *a.tabConfirmation
			a.mu.Unlock()
			if err := a.confirmTabClose(Command{Text: "wrong", Confirmed: true}); err == nil {
				t.Fatal("錯誤 token 通過")
			}
			a.mu.Lock()
			opened := a.views[serial].Opened
			a.mu.Unlock()
			if !opened {
				t.Fatal("失效確認不應關閉")
			}
			if err := a.prepareTabClose(serial); err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			proof = *a.tabConfirmation
			a.mu.Unlock()
			if err := a.confirmTabClose(Command{Text: proof.Token, Confirmed: true}); err != nil {
				t.Fatal(err)
			}
			v := waitView(t, a, serial, func(v View) bool { return v.BrowseStatus == "closed" || v.BrowseStatus == "close-failed" })
			if fail != v.Opened || fail && v.Error == "" {
				t.Fatal("斷線失敗必須保留標籤與錯誤", v)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			count := 0
			for _, cmd := range f.commands {
				if strings.HasPrefix(cmd, "disconnect") {
					count++
					if cmd != "disconnect "+serial {
						t.Fatal(cmd)
					}
				}
				if strings.Contains(cmd, "kill-server") || strings.Contains(cmd, "unpair") {
					t.Fatal(cmd)
				}
			}
			if count != 1 {
				t.Fatal(count)
			}
		})
	}
}

func TestTabCloseDoesNotHidePendingRecoveryOrDisconnectUSB(t *testing.T) {
	for _, pending := range []bool{false, true} {
		t.Run(fmt.Sprint(pending), func(t *testing.T) {
			a, err := Open(t.TempDir(), true)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			f := &catalogRunner{}
			a.mu.Lock()
			a.client = adb.New("fake", f)
			// A new connection cannot authorize restoration of an old operation.
			id := device.Identity{ID: "reliable-phone", User: 0, Session: "new-session"}
			a.views["usb"] = View{Serial: "usb", State: "device", Opened: true, BrowseStatus: "ready", Identity: id}
			a.mu.Unlock()
			if pending {
				op := playstore.Operation{Format: 1, ID: playstore.NewID(), Device: id.ID, User: id.User, Session: "old-session", Install: "installation", Status: "disabled", At: time.Now()}
				if err := (recoveryRecords{a}).Put(a.ctx, "store-operation", op.ID, op); err != nil {
					t.Fatal(err)
				}
			}
			if err := a.prepareTabClose("usb"); err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			proof := *a.tabConfirmation
			a.mu.Unlock()
			if err := a.confirmTabClose(Command{Text: proof.Token, Confirmed: true}); err != nil {
				t.Fatal(err)
			}
			v := waitView(t, a, "usb", func(v View) bool { return v.BrowseStatus == "closed" || v.BrowseStatus == "close-failed" })
			if pending && !v.Opened {
				t.Fatal("未復原不得隱藏標籤")
			}
			if !pending && v.Opened {
				t.Fatal(v.Error)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			for _, cmd := range f.commands {
				if strings.HasPrefix(cmd, "disconnect") {
					t.Fatal("USB 不得中斷共用 ADB", cmd)
				}
			}
		})
	}
}

func TestBrowserSettingsChangeCancelsOldWorkAndConfirmation(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx, cancel := context.WithCancel(a.ctx)
	a.mu.Lock()
	a.browsers = map[string]worker{"usb": {ctx: ctx, cancel: cancel}}
	a.views["usb"] = View{Serial: "usb", Opened: true, BrowseStatus: "ready"}
	a.tabConfirmation = &TabConfirmation{Serial: "usb"}
	query := a.tabCloseQueryID
	a.mu.Unlock()
	a.stopWorkers()
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() == nil || len(a.browsers) != 0 || a.tabConfirmation != nil || a.tabCloseQueryID == query || !a.views["usb"].Opened || a.views["usb"].BrowseStatus != "failed" {
		t.Fatal("舊工作須取消、舊確認須失效，標籤及錯誤仍須可見")
	}
}

func TestMDNSTabClosesOriginalTransportNeverUnlistedIP(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	serial := "phone._adb-tls-connect._tcp"
	f := &catalogRunner{mdns: serial}
	a.mu.Lock()
	a.client = adb.New("fake-only", f)
	a.views[serial] = View{Serial: serial, State: "device"}
	a.mu.Unlock()
	if err := a.openDevice(serial); err != nil {
		t.Fatal(err)
	}
	waitView(t, a, serial, func(v View) bool { return !v.InstalledAt.IsZero() })
	if err := a.prepareTabClose(serial); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var p TabConfirmation
	for time.Now().Before(deadline) {
		a.mu.Lock()
		if a.tabConfirmation != nil {
			p = *a.tabConfirmation
		}
		a.mu.Unlock()
		if p.Token != "" {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if p.Token == "" || p.Target != serial || p.Endpoint != "192.0.2.1:5555" {
		t.Fatal(p)
	}
	if err := a.confirmTabClose(Command{Text: p.Token, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	v := waitView(t, a, serial, func(v View) bool { return v.BrowseStatus == "closed" || v.BrowseStatus == "close-failed" })
	if v.Opened || v.Error != "" {
		t.Fatal(v.Error)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, cmd := range f.commands {
		if strings.HasPrefix(cmd, "disconnect") {
			count++
			if cmd != "disconnect "+serial {
				t.Fatal(cmd)
			}
		}
		if strings.HasPrefix(cmd, "-s 192.0.2.1") || strings.HasPrefix(cmd, "connect ") || strings.HasPrefix(cmd, "pair ") || strings.Contains(cmd, "kill-server") {
			t.Fatal("未授權或錯誤目標", cmd)
		}
	}
	if count != 1 {
		t.Fatal(count)
	}
}
