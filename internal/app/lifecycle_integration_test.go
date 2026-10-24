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

// This runner is the only process boundary used by these tests. Even commands
// that change state modify only the fixture, never an executable or a phone.
type lifecyclePhone struct {
	offline           bool
	original, enabled int
	version           int
	writes            []int
}

type lifecycleRunner struct {
	mu           sync.Mutex
	phones       map[string]*lifecyclePhone
	active, peak int
	perPhone     map[string]int
	overlapped   bool
	unexpected   []string
	overviewGate <-chan struct{}
	blocked      chan string
}

func newLifecycleRunner() *lifecycleRunner {
	r := &lifecycleRunner{phones: make(map[string]*lifecyclePhone), perPhone: make(map[string]int), blocked: make(chan string, 16)}
	for i, serial := range []string{"one", "two", "three", "four"} {
		r.phones[serial] = &lifecyclePhone{original: i % 2, enabled: i % 2}
	}
	return r
}

func (r *lifecycleRunner) Run(ctx context.Context, _ string, args []string, _ io.Reader, _ int) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r.mu.Lock()
	if len(args) > 0 && args[0] == "devices" {
		var out strings.Builder
		out.WriteString("List of devices attached\n")
		for _, serial := range []string{"one", "two", "three", "four"} {
			if !r.phones[serial].offline {
				fmt.Fprintf(&out, "%s device model:Fixture\n", serial)
			}
		}
		r.mu.Unlock()
		return []byte(out.String()), nil
	}
	if len(args) != 4 || args[0] != "-s" || args[2] != "shell" || r.phones[args[1]] == nil {
		r.unexpected = append(r.unexpected, fmt.Sprint(args))
		r.mu.Unlock()
		return nil, fmt.Errorf("不允許的假命令：%v", args)
	}
	serial, cmd := args[1], args[3]
	r.active++
	r.perPhone[serial]++
	if r.active > r.peak {
		r.peak = r.active
	}
	r.overlapped = r.overlapped || r.perPhone[serial] > 1
	gate := r.overviewGate
	offline := r.phones[serial].offline
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		r.active--
		r.perPhone[serial]--
		r.mu.Unlock()
	}()
	if offline {
		return nil, fmt.Errorf("受控斷線")
	}
	if cmd == "'cat' '/proc/meminfo'" && gate != nil {
		select {
		case r.blocked <- serial:
		default:
		}
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var out string
	statScript, _ := adb.Quote(`for p do printf '__GO_ADB_STAT__:%s\n' "$p"; cat "/proc/$p/stat" 2>/dev/null; printf '\n'; done`)
	batchStat := "'sh' '-c' " + statScript + " 'go-adb-stat' '123'"
	switch {
	case cmd == "'sh' '-c' 'getprop sys.boot_completed && getprop ro.serialno && cat /proc/sys/kernel/random/boot_id && am get-current-user'":
		out = "1\nlifecycle-fixture-" + serial + "\n11111111-1111-1111-1111-111111111111\n0\n"
	case cmd == "'getprop' 'sys.boot_completed'":
		out = "1"
	case cmd == "'getprop' 'ro.serialno'":
		out = "lifecycle-fixture-" + serial
	case cmd == "'cat' '/proc/sys/kernel/random/boot_id'":
		out = "11111111-1111-1111-1111-111111111111"
	case cmd == "'am' 'get-current-user'":
		out = "0"
	case cmd == "'pm' 'list' 'packages' '-U' '--user' '0'":
		out = "package:org.example.game uid:10123\npackage:com.android.vending uid:10050\n"
	case cmd == "'pm' 'list' 'packages' '-s' '-U' '--user' '0'":
		out = "package:com.android.vending uid:10050\n"
	case cmd == "'pm' 'list' 'packages' '-d' '-U' '--user' '0'":
		if r.phones[serial].enabled >= 2 {
			out = "package:com.android.vending uid:10050\n"
		}
		return []byte(out), nil
	case cmd == "'cat' '/proc/meminfo'":
		out = "MemTotal: 4194304 kB\nMemAvailable: 2097152 kB\n"
	case cmd == "'dumpsys' 'activity' 'processes'":
		out = " *APP* UID 10123 ProcessRecord{abc 123:custom.worker/u0a123}\n  packageList={org.example.game}"
	case cmd == "'cat' '/proc/123/stat'" || cmd == batchStat:
		fields := make([]string, 20)
		for i := range fields {
			fields[i] = "0"
		}
		fields[0], fields[19] = "S", "100"
		out = "123 (worker) " + strings.Join(fields, " ")
		if cmd == batchStat {
			out = "__GO_ADB_STAT__:123\n" + out + "\n"
		}
	case cmd == "'dumpsys' 'meminfo' '123'":
		out = " TOTAL PSS: 1024 TOTAL RSS: 2048"
	case cmd == "'dumpsys' 'meminfo' '--oom'":
		out = "Total PSS by process:\n  1,024K: custom.worker (pid 123)\nTotal PSS by OOM adjustment:\n"
	case cmd == "'dumpsys' 'activity' 'activities'":
		out = "mResumedActivity: ActivityRecord{abc u0 org.example.game/.Main t1}"
	case cmd == "'pm' 'help'":
		out = "Package manager (package) commands:\n  enable [--user USER_ID] PACKAGE_OR_COMPONENT\n  disable-user [--user USER_ID] PACKAGE_OR_COMPONENT\n  default-state [--user USER_ID] PACKAGE_OR_COMPONENT\n"
	case strings.HasPrefix(cmd, "'dumpsys' 'package' "):
		pkg, uid, enabled := "org.example.game", 10123, 0
		version := 1
		if cmd == "'dumpsys' 'package' 'com.android.vending'" {
			pkg, uid, enabled = playstore.Package, 10050, r.phones[serial].enabled
			if r.phones[serial].version != 0 {
				version = r.phones[serial].version
			}
		} else if cmd != "'dumpsys' 'package' 'org.example.game'" {
			break
		}
		out = fmt.Sprintf("Package [%s] (123):\n userId=%d\n codePath=/data/app/%s\n firstInstallTime=2026-01-01\n versionCode=%d\n flags=[ HAS_CODE ]\n User 0: installed=true hidden=false suspended=false enabled=%d\n", pkg, uid, pkg, version, enabled)
	case cmd == "'pm' 'disable-user' '--user' '0' 'com.android.vending'":
		r.phones[serial].enabled = 3
		r.phones[serial].writes = append(r.phones[serial].writes, 3)
		return nil, nil
	case cmd == "'pm' 'enable' '--user' '0' 'com.android.vending'":
		r.phones[serial].enabled = 1
		r.phones[serial].writes = append(r.phones[serial].writes, 1)
		return nil, nil
	case cmd == "'pm' 'default-state' '--user' '0' 'com.android.vending'":
		r.phones[serial].enabled = 0
		r.phones[serial].writes = append(r.phones[serial].writes, 0)
		return nil, nil
	}
	if out == "" {
		r.unexpected = append(r.unexpected, cmd)
		return nil, fmt.Errorf("不允許的假命令：%s", cmd)
	}
	return []byte(out), nil
}

func awaitLifecycle(t *testing.T, a *Application, description string, ready func(Snapshot) bool) Snapshot {
	t.Helper()
	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	var last Snapshot
	for {
		select {
		case last = <-a.Updates:
			if ready(last) {
				return last
			}
		case <-timer.C:
			t.Fatalf("等待 %s 逾時：%s，裝置=%+v", description, last.Message, last.Devices)
		}
	}
}

func awaitBlockedOverview(t *testing.T, r *lifecycleRunner) {
	t.Helper()
	select {
	case <-r.blocked:
	case <-time.After(10 * time.Second):
		t.Fatal("監測 lane 未進入可取消的慢查詢")
	}
}

func TestFourMonitoringLanesReconnectAndCloseRecovery(t *testing.T) {
	for _, reconnect := range []bool{false, true} {
		t.Run(fmt.Sprintf("reconnect=%t", reconnect), func(t *testing.T) {
			a, err := Open(t.TempDir(), true)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			r := newLifecycleRunner()
			gate := make(chan struct{})
			r.overviewGate = gate
			client := adb.New("fake-only-never-executed", r)
			serials := []string{"one", "two", "three", "four"}
			a.mu.Lock()
			a.client, a.smoke = client, false
			a.mu.Unlock()
			for _, serial := range serials {
				id, err := (&device.Android{Client: client, Serial: serial}).ReadIdentity(a.ctx)
				if err != nil {
					t.Fatal(err)
				}
				a.mu.Lock()
				a.views[serial] = View{Serial: serial, State: "device"}
				a.settings.Tracked[scope(id)] = []string{"org.example.game"}
				a.mu.Unlock()
			}
			for _, serial := range serials {
				if err := a.toggle(serial); err != nil {
					t.Fatal(err)
				}
			}
			awaitBlockedOverview(t, r)
			awaitBlockedOverview(t, r)
			r.mu.Lock()
			peak, overlap := r.peak, r.overlapped
			r.mu.Unlock()
			if peak != 2 || overlap {
				t.Fatalf("排程槽不符：peak=%d, same-phone=%t", peak, overlap)
			}
			close(gate)
			s := awaitLifecycle(t, a, "四台三種採樣 lane 完成", func(s Snapshot) bool {
				if len(s.Devices) != 4 {
					return false
				}
				for _, v := range s.Devices {
					if v.At.IsZero() || v.RankingAt.IsZero() || len(v.Apps) != 1 || v.Apps[0].Status != "valid" || len(v.AppRanking) != 1 || v.AppRanking[0].Status != "valid" {
						return false
					}
				}
				return true
			})
			old := s.Devices[0].Identity
			oldSerial := s.Devices[0].Serial
			for _, serial := range serials {
				for _, c := range []Command{{Kind: "game-start", Serial: serial, Package: "org.example.game"}, {Kind: "prepare-store-disable", Serial: serial}} {
					if err := a.command(c); err != nil {
						t.Fatal(err)
					}
				}
				a.mu.Lock()
				token := a.storeConfirmation.Token
				a.mu.Unlock()
				if err := a.command(Command{Kind: "confirm-store", Text: token, Confirmed: true}); err != nil {
					t.Fatal(err)
				}
			}
			if reconnect {
				if err := a.command(Command{Kind: "rule-mode", Serial: oldSerial, Text: "armed", Confirmed: true}); err != nil {
					t.Fatal(err)
				}
				r.mu.Lock()
				r.phones[oldSerial].offline = true
				r.mu.Unlock()
				awaitLifecycle(t, a, "真實監測 lane 偵測假斷線", func(s Snapshot) bool {
					for _, v := range s.Devices {
						if v.Serial == oldSerial {
							return !v.Selected
						}
					}
					return false
				})
				r.mu.Lock()
				r.phones[oldSerial].offline = false
				r.mu.Unlock()
				a.resumeSelected()
				a.mu.Lock()
				selected := a.views[oldSerial].Selected
				a.mu.Unlock()
				if selected {
					t.Fatal("斷線恢復後不應自動開始 RAM 監測")
				}
				if err := a.command(Command{Kind: "monitor", Serial: oldSerial}); err != nil {
					t.Fatal(err)
				}
				s = awaitLifecycle(t, a, "手動重新開始唯讀採樣", func(s Snapshot) bool {
					for _, v := range s.Devices {
						if v.Serial == oldSerial {
							return v.Selected && v.Identity.Session != old.Session && !v.At.IsZero() && len(v.Apps) == 1
						}
					}
					return false
				})
				for _, v := range s.Devices {
					if v.Serial == oldSerial && (v.AutomationMode != "observe" || v.Root != nil || v.Identity.ID != old.ID) {
						t.Fatal("重連恢復了副作用授權或混淆手機")
					}
				}
			}
			// Hold real overview lanes, not an injected finishClose callback. Close
			// must cancel their active/queued ADB work before restoring stores.
		drain:
			for {
				select {
				case <-r.blocked:
				default:
					break drain
				}
			}
			r.mu.Lock()
			r.overviewGate = make(chan struct{})
			r.mu.Unlock()
			awaitBlockedOverview(t, r)
			a.RequestClose()
			phase := "ready"
			if reconnect {
				phase = "blocked"
			}
			s = awaitLifecycle(t, a, "關閉完成："+phase, func(s Snapshot) bool {
				return s.Closing != nil && s.Closing.Phase == phase
			})
			r.mu.Lock()
			for _, serial := range serials {
				p := r.phones[serial]
				want := p.original
				if reconnect && serial == oldSerial {
					want = 3
				}
				if p.enabled != want || len(p.writes) != 2 && !(reconnect && serial == oldSerial && len(p.writes) == 1) {
					t.Errorf("%s 還原不符：enabled=%d, writes=%v", serial, p.enabled, p.writes)
				}
			}
			if r.peak > 2 || r.overlapped || len(r.unexpected) != 0 {
				t.Errorf("排程或命令邊界不符：peak=%d, overlap=%t, unexpected=%v", r.peak, r.overlapped, r.unexpected)
			}
			r.mu.Unlock()
			files, err := a.recovery.Load()
			if err != nil || len(files) != 4 {
				t.Fatalf("未保留四組獨立證據：%v %v", files, err)
			}
			for _, op := range files {
				var stored playstore.Operation
				if err := a.db.Get(a.ctx, "store-operation", op.ID, &stored); err != nil || stored != op {
					t.Fatalf("資料庫與獨立證據不一致：%v %v", stored, err)
				}
				if reconnect && op.Device == old.ID {
					if playstore.Closed(op) || len(s.Pending) != 1 || s.Pending[0].ID != op.ID {
						t.Fatal("舊連線授權被沿用或未結證據遺失")
					}
				} else if op.Status != "restored" {
					t.Fatal("同連線已授權復原未完成", op)
				}
			}
			if !reconnect && len(s.Pending) != 0 {
				t.Fatal("全部核對完成仍留待復原項目")
			}
			if err := a.Close(); err != nil {
				t.Fatal(err)
			}
			states := a.games.Snapshot()
			if len(states) != 4 {
				t.Fatal("遊戲工作階段遺失", states)
			}
			for _, g := range states {
				if g.Current == nil || g.Current.Status != "interrupted" {
					t.Fatalf("監測結束後遊戲仍為活躍：%+v", g.Current)
				}
			}
		})
	}
}
