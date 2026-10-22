package automation

import (
	"context"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/store"
)

type stopRunner struct {
	front, shared, home, unknown, changed, timeout bool
	sent, packages                                 int
	onSend                                         func()
}

func (f *stopRunner) Run(_ context.Context, _ string, args []string, _ io.Reader, _ int) ([]byte, error) {
	cmd := args[len(args)-1]
	switch {
	case strings.Contains(cmd, "'sys.boot_completed'"):
		return []byte("1"), nil
	case strings.Contains(cmd, "'ro.serialno'"):
		return []byte("fake-test-serial"), nil
	case strings.Contains(cmd, "/boot_id'"):
		return []byte("11111111-1111-1111-1111-111111111111"), nil
	case strings.Contains(cmd, "'get-current-user'"):
		return []byte("0"), nil
	case cmd == "'dumpsys' 'package' 'org.example.app'":
		f.packages++
		version := "1"
		if f.changed && f.packages > 1 {
			version = "2"
		}
		return []byte("Package [org.example.app] (123):\n userId=10123\n codePath=/data/app/test\n firstInstallTime=2026-01-01\n versionCode=" + version + "\n flags=[ HAS_CODE ]\n User 0: installed=true hidden=false suspended=false enabled=0\n"), nil
	case strings.Contains(cmd, "'list' 'packages'"):
		s := "package:org.example.app uid:10123\n"
		if f.shared {
			s += "package:org.other.app uid:10123\n"
		}
		return []byte(s), nil
	case strings.Contains(cmd, "'resolve-activity'"):
		if f.home {
			return []byte("org.example.app/.Home"), nil
		}
		return []byte("org.example.launcher/.Home"), nil
	case strings.Contains(cmd, "'default_input_method'"):
		return []byte("org.example.ime/.IME"), nil
	case cmd == "'dumpsys' 'activity' 'activities'":
		if f.unknown {
			return []byte("unsupported"), nil
		}
		pkg := "org.example.other"
		if f.front {
			pkg = "org.example.app"
		}
		return []byte("mResumedActivity: ActivityRecord{abc u0 " + pkg + "/.Main t1}"), nil
	case strings.Contains(cmd, "'force-stop'"):
		f.sent++
		if f.onSend != nil {
			f.onSend()
		}
		if f.timeout {
			return nil, context.DeadlineExceeded
		}
		return nil, nil
	}
	return nil, fmt.Errorf("unexpected fake command: %s", cmd)
}

func TestStopExecutorSafety(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		fake                    stopRunner
		allow, guard, emergency bool
		sends                   int
	}{
		{name: "background", sends: 1}, {name: "foreground", fake: stopRunner{front: true}}, {name: "foreground_explicit", fake: stopRunner{front: true}, allow: true, sends: 1},
		{name: "unknown", fake: stopRunner{unknown: true}}, {name: "shared_uid", fake: stopRunner{shared: true}}, {name: "home", fake: stopRunner{home: true}},
		{name: "updated", fake: stopRunner{changed: true}}, {name: "policy_changed", guard: true}, {name: "emergency", emergency: true}, {name: "timeout", fake: stopRunner{timeout: true}, sends: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			a := &device.Android{Client: adb.New("fake-only", &tc.fake), Serial: "fake"}
			a.Identity, err = a.ReadIdentity(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			a.Identity.Session = "session"
			p, err := a.Package(context.Background(), "org.example.app")
			if err != nil {
				t.Fatal(err)
			}
			x := &Executor{DB: db}
			x.Emergency.Store(tc.emergency)
			request := Stop{Android: a, Package: p.Name, Install: p.Install, Confirmed: true, AllowForeground: tc.allow, Guard: func(context.Context) error {
				if tc.guard {
					return fmt.Errorf("changed")
				}
				return nil
			}}
			err = x.Run(context.Background(), request)
			if tc.fake.sent != tc.sends {
				t.Fatalf("sent %d want %d: %v", tc.fake.sent, tc.sends, err)
			}
			if tc.sends == 0 && err == nil {
				t.Fatal("refusal returned success")
			}
			if tc.fake.timeout {
				_ = x.Run(context.Background(), request)
				if tc.fake.sent != 1 {
					t.Fatal("unknown retried")
				}
			}
			events, e := db.Events(context.Background(), "", 100)
			if e != nil {
				t.Fatal(e)
			}
			if tc.sends == 1 && (len(events) != 1 || events[0].Result == "prepared") {
				t.Fatalf("missing terminal audit: %+v", events)
			}
		})
	}
}

func TestStopAuditFailureAfterUnknownDisablesExecutor(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	f := &stopRunner{timeout: true}
	f.onSend = func() { _ = db.Close() }
	a := &device.Android{Client: adb.New("fake-only", f), Serial: "fake"}
	a.Identity, err = a.ReadIdentity(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	a.Identity.Session = "session"
	p, err := a.Package(context.Background(), "org.example.app")
	if err != nil {
		t.Fatal(err)
	}
	x := &Executor{DB: db}
	if err = x.Run(context.Background(), Stop{Android: a, Package: p.Name, Install: p.Install, Confirmed: true, Guard: func(context.Context) error { return nil }}); err == nil || !x.Emergency.Load() {
		t.Fatal("audit failure did not disable executor", err)
	}
}

func TestAutomaticRequiresDispatchCheckAndExcludesOwnPrepared(t *testing.T) {
	db, e := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	f := &stopRunner{}
	a := &device.Android{Client: adb.New("fake-only", f), Serial: "fake"}
	a.Identity, e = a.ReadIdentity(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	a.Identity.Session = "session"
	p, e := a.Package(context.Background(), "org.example.app")
	if e != nil {
		t.Fatal(e)
	}
	x := &Executor{DB: db}
	v := Stop{Android: a, Package: p.Name, Install: p.Install, Automatic: true, Confirmed: true, Reason: "rule evidence", Guard: func(context.Context) error { return nil }}
	if e = x.Run(context.Background(), v); e == nil || f.sent != 0 {
		t.Fatal("missing dispatch guard accepted", e)
	}
	var ids []int64
	v.BeforeSend = func(ctx context.Context, id int64) error {
		ids = append(ids, id)
		events, err := db.RecentStops(ctx, a.Identity.ID, 0, time.Now().Add(-time.Hour), id)
		if err != nil {
			return err
		}
		if len(events) != 0 {
			return fmt.Errorf("own prepared not excluded")
		}
		return nil
	}
	if e = x.Run(context.Background(), v); e != nil || f.sent != 1 {
		t.Fatal(e, f.sent)
	}
	if len(ids) != 2 || ids[0] != 0 || ids[1] == 0 {
		t.Fatal(ids)
	}
	events, e := db.Events(context.Background(), "", 100)
	if e != nil || len(events) != 1 || !strings.Contains(events[0].Detail, "rule evidence") {
		t.Fatal(events, e)
	}
}
