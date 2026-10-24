package app

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/memory"
	"github.com/bestpika/go-adb-ui/internal/store"
)

type ruleRunner struct {
	foreground       string
	unknown, timeout bool
	sent             []string
	packages         int
	onPackage        func(int)
}

func (f *ruleRunner) Run(_ context.Context, _ string, args []string, _ io.Reader, _ int) ([]byte, error) {
	cmd := args[len(args)-1]
	switch {
	case strings.Contains(cmd, "'sys.boot_completed'"):
		return []byte("1"), nil
	case strings.Contains(cmd, "'ro.serialno'"):
		return []byte("rule-test-device"), nil
	case strings.Contains(cmd, "/boot_id'"):
		return []byte("11111111-1111-1111-1111-111111111111"), nil
	case strings.Contains(cmd, "'get-current-user'"):
		return []byte("0"), nil
	case strings.HasPrefix(cmd, "'dumpsys' 'package' "):
		f.packages++
		if f.onPackage != nil {
			f.onPackage(f.packages)
		}
		pkg, uid := "org.example.small", 10123
		if strings.Contains(cmd, "org.example.large") {
			pkg, uid = "org.example.large", 10124
		}
		return []byte(fmt.Sprintf("Package [%s] (123):\n userId=%d\n codePath=/data/app/test\n firstInstallTime=2026-01-01\n versionCode=1\n flags=[ HAS_CODE ]\n User 0: installed=true hidden=false suspended=false enabled=0\n", pkg, uid)), nil
	case strings.Contains(cmd, "'list' 'packages'"):
		return []byte("package:org.example.small uid:10123\npackage:org.example.large uid:10124\n"), nil
	case strings.Contains(cmd, "'resolve-activity'"):
		return []byte("org.example.launcher/.Home"), nil
	case strings.Contains(cmd, "'default_input_method'"):
		return []byte("org.example.ime/.IME"), nil
	case cmd == "'dumpsys' 'activity' 'activities'":
		if f.unknown {
			return []byte("unknown"), nil
		}
		pkg := f.foreground
		if pkg == "" {
			pkg = "org.example.other"
		}
		return []byte("mResumedActivity: ActivityRecord{abc u0 " + pkg + "/.Main t1}"), nil
	case strings.Contains(cmd, "'force-stop'"):
		f.sent = append(f.sent, cmd)
		if f.timeout {
			return nil, context.DeadlineExceeded
		}
		return nil, nil
	}
	return nil, fmt.Errorf("unexpected fake command: %s", cmd)
}

func TestIntegratedRuleSafetyAndArbitration(t *testing.T) {
	for _, tc := range []struct {
		name       string
		armed, low bool
		both       bool
		mutate     func(*Application, *ruleRunner, *device.Android)
		want       int
	}{
		{name: "highest_pss_only", armed: true, want: 1},
		{name: "observation"},
		{name: "low_ram", armed: true, low: true, want: 1},
		{name: "both_rules_single_attempt", armed: true, low: true, both: true, want: 1},
		{name: "session_changed_during_check", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			ruleViewChange(a, f, d, func(v *View) { v.Identity.Session = "replacement-session" })
		}},
		{name: "latest_below_threshold", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			ruleViewChange(a, f, d, func(v *View) {
				v.Apps = append([]device.AppReading(nil), v.Apps...)
				for i := range v.Apps {
					if v.Apps[i].Package == "org.example.large" {
						n := int64(1)
						v.Apps[i].PSS, v.Apps[i].Started = &n, time.Now()
					}
				}
			})
		}},
		{name: "latest_sample_removed", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			ruleViewChange(a, f, d, func(v *View) { v.Apps = nil })
		}},
		{name: "reconnected_runtime_during_check", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			f.onPackage = func(n int) {
				if n == 3 {
					a.mu.Lock()
					w := a.workers[d.Serial]
					w.auto = newAutoRuntime()
					a.workers[d.Serial] = w
					a.mu.Unlock()
				}
			}
		}},
		{name: "user_changed_during_check", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			f.onPackage = func(n int) {
				if n == 3 {
					a.mu.Lock()
					v := a.views[d.Serial]
					v.Identity.User = 10
					a.views[d.Serial] = v
					a.mu.Unlock()
				}
			}
		}},
		{name: "new_invalid_sample_during_check", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			f.onPackage = func(n int) {
				if n == 3 {
					a.mu.Lock()
					v := a.views[d.Serial]
					for i := range v.Apps {
						if v.Apps[i].Package == "org.example.large" {
							v.Apps[i].Started = time.Now()
							v.Apps[i].Status = "query_failed"
							v.Apps[i].PSS = nil
						}
					}
					a.views[d.Serial] = v
					a.mu.Unlock()
				}
			}
		}},
		{name: "unknown_foreground", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) { f.unknown = true }},
		{name: "both_foreground_and_protected", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			f.foreground = "org.example.small"
			a.settings.Protected[scope(d.Identity)] = []string{"org.example.large"}
		}},
		{name: "expired_pss", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			v := a.views[d.Serial]
			for i := range v.Apps {
				v.Apps[i].Started = time.Now().Add(-21 * time.Second)
			}
			a.views[d.Serial] = v
		}},
		{name: "missing_available", armed: true, low: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			v := a.views[d.Serial]
			v.Overview.Available = nil
			a.views[d.Serial] = v
		}},
		{name: "stale_overview", armed: true, low: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			v := a.views[d.Serial]
			v.Started = time.Now().Add(-11 * time.Second)
			a.views[d.Serial] = v
		}},
		{name: "protected_after_safety_query", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			f.onPackage = func(n int) {
				if n == 3 {
					a.mu.Lock()
					a.settings.Protected[scope(d.Identity)] = []string{"org.example.large"}
					a.mu.Unlock()
				}
			}
		}},
		{name: "manual_attempt_cooldown", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			_, e := a.db.Audit(context.Background(), store.Event{At: time.Now(), Device: d.Identity.ID, User: 0, Package: "org.example.other", Kind: "force-stop", Result: "unknown"})
			if e != nil {
				t.Fatal(e)
			}
		}},
		{name: "timeout_disarms", armed: true, want: 1, mutate: func(a *Application, f *ruleRunner, d *device.Android) { f.timeout = true }},
		{name: "unresolved_prepared", armed: true, mutate: func(a *Application, f *ruleRunner, d *device.Android) {
			if _, e := a.db.Audit(context.Background(), store.Event{At: time.Now().Add(-24 * time.Hour), Device: d.Identity.ID, User: 0, Package: "org.example.other", Kind: "force-stop", Result: "prepared"}); e != nil {
				t.Fatal(e)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, err := Open(t.TempDir(), true)
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			f := &ruleRunner{}
			d := &device.Android{Serial: "fake", Client: adb.New("fake-only", f)}
			d.Identity, err = d.ReadIdentity(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			d.Identity.Session = "session"
			ctx, cancel := context.WithCancel(a.ctx)
			defer cancel()
			rt := newAutoRuntime()
			rt.engine.Armed = tc.armed
			if tc.armed {
				rt.mode = "armed"
			}
			now := time.Now()
			small, large, available := int64(2<<20), int64(3<<20), int64(5)
			s := config.Rules{Allowed: []string{"org.example.small", "org.example.large"}, Thresholds: map[string]int64{}, Low: tc.low}
			if !tc.low || tc.both {
				s.Thresholds = map[string]int64{"org.example.small": 1 << 20, "org.example.large": 1 << 20}
			}
			a.settings.Rules[scope(d.Identity)] = s
			v := View{Serial: d.Serial, Identity: d.Identity, Started: now.Add(-time.Second), Overview: memory.Overview{Total: 100, Available: &available}, Apps: []device.AppReading{{Package: "org.example.small", Started: now.Add(-time.Second), Status: "valid", PSS: &small}, {Package: "org.example.large", Started: now.Add(-time.Second), Status: "valid", PSS: &large}}}
			a.workers[d.Serial] = worker{ctx: ctx, cancel: cancel, android: d, auto: rt}
			a.views[d.Serial] = v
			for offset := 31; offset >= 6; offset -= 5 {
				for _, r := range v.Apps {
					kinds := []bool{tc.low}
					if tc.both {
						kinds = []bool{false, true}
					}
					for _, low := range kinds {
						e, period := ruleEvidence(v, r, a.settings, map[string]bool{}, true, low, now)
						e.At = now.Add(-time.Duration(offset) * time.Second)
						rt.engine.Check(e, e.At, period, low)
					}
				}
			}
			if tc.mutate != nil {
				tc.mutate(a, f, d)
			}
			a.evaluateRules(ctx, d)
			if len(f.sent) != tc.want {
				t.Fatalf("sent=%v want=%d status=%+v", f.sent, tc.want, a.views[d.Serial])
			}
			if tc.want == 1 && !strings.Contains(f.sent[0], "org.example.large") {
				t.Fatal("not highest PSS", f.sent)
			}
			if f.timeout && rt.mode != "observe" {
				t.Fatal("timeout retained authorization")
			}
			if tc.both {
				a.evaluateRules(ctx, d)
				events, e := a.db.RecentStops(ctx, d.Identity.ID, 0, now.Add(-time.Minute), 0)
				if e != nil || len(events) != 1 || len(f.sent) != 1 {
					t.Fatalf("both rules duplicated attempt: sent=%v events=%+v err=%v", f.sent, events, e)
				}
			}
		})
	}
}

func ruleViewChange(a *Application, f *ruleRunner, d *device.Android, change func(*View)) {
	f.onPackage = func(n int) {
		if n == 3 {
			a.mu.Lock()
			v := a.views[d.Serial]
			change(&v)
			a.views[d.Serial] = v
			a.mu.Unlock()
		}
	}
}

func TestRuleSettingsPersistWithoutAuthorization(t *testing.T) {
	dir := t.TempDir()
	a, e := Open(dir, true)
	if e != nil {
		t.Fatal(e)
	}
	id := device.Identity{ID: "device", Session: "session", User: 0}
	ctx, cancel := context.WithCancel(a.ctx)
	rt := newAutoRuntime()
	rt.mode = "armed"
	rt.engine.Armed = true
	a.workers["fake"] = worker{ctx: ctx, cancel: cancel, android: &device.Android{}, auto: rt}
	a.views["fake"] = View{Identity: id}
	if e = a.ruleCommand(Command{Kind: "rule-threshold", Serial: "fake", Package: "org.example.app", Text: "512"}); e != nil {
		t.Fatal(e)
	}
	if rt.mode != "observe" || rt.engine.Armed {
		t.Fatal("editing did not revoke authorization")
	}
	if len(a.settings.Tracked[scope(id)]) != 0 {
		t.Fatal("rule overwrote manual tracking")
	}
	if e = a.Close(); e != nil {
		t.Fatal(e)
	}
	a, e = Open(dir, true)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	if a.settings.Rules[scope(id)].Thresholds["org.example.app"] != 512<<20 {
		t.Fatal("threshold lost")
	}
	if newAutoRuntime().mode != "observe" || len(a.workers) != 0 {
		t.Fatal("authorization restored")
	}
}
