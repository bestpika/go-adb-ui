package device

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

func TestInstalledIdentity(t *testing.T) {
	v, e := ParseInstalled("package:org.example.game uid:1010123\npackage:org.example.other uid:1010124", 10)
	if e != nil || len(v) != 2 || v[0].UID != 1010123 {
		t.Fatalf("%+v %v", v, e)
	}
	for _, s := range []string{"package:org.example.game uid:10123", "package:org.example.game", "package:org.example.game uid:1010123\npackage:org.example.game uid:1010123"} {
		if _, e := ParseInstalled(s, 10); e == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}

type processRunner struct {
	change, shared, denied, persistent bool
	stats                              int
}

func (f *processRunner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	cmd := args[len(args)-1]
	switch cmd {
	case "'getprop' 'sys.boot_completed'":
		return []byte("1"), nil
	case "'getprop' 'ro.serialno'":
		return []byte("test-device"), nil
	case "'cat' '/proc/sys/kernel/random/boot_id'":
		return []byte("11111111-1111-1111-1111-111111111111"), nil
	case "'am' 'get-current-user'":
		return []byte("0"), nil
	case "'pm' 'list' 'packages' '-U' '--user' '0'":
		s := "package:org.example.game uid:10123\npackage:android uid:1000"
		if f.shared {
			s += "\npackage:org.example.shared uid:10123"
		}
		return []byte(s), nil
	case "'dumpsys' 'activity' 'processes'":
		header := "*APP*"
		if f.persistent {
			header = "*PERS*"
		}
		return []byte(" " + header + " UID 10123 ProcessRecord{abc 123:custom.worker/u0a123}\n  packageList={org.example.game}"), nil
	case "'cat' '/proc/123/stat'":
		if f.denied {
			return nil, fmt.Errorf("permission denied")
		}
		f.stats++
		fields := make([]string, 20)
		for i := range fields {
			fields[i] = "0"
		}
		fields[0] = "S"
		fields[19] = "100"
		if f.change && f.stats > 1 {
			fields[19] = "200"
		}
		return []byte("123 (worker) " + strings.Join(fields, " ")), nil
	case "'dumpsys' 'meminfo' '123'":
		return []byte(" TOTAL PSS: 1024 TOTAL RSS: 2048"), nil
	default:
		return nil, fmt.Errorf("unexpected fake command: %s", cmd)
	}
}

func TestAppMemoryFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		runner       processRunner
	}{
		{"valid", "valid", processRunner{}}, {"pid_reused", "process_changed", processRunner{change: true}}, {"shared", "shared_uid", processRunner{shared: true}}, {"permission", "permission_or_lifecycle", processRunner{denied: true}},
		{"persistent", "valid", processRunner{persistent: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := Android{Client: adb.New("never-real-adb", &tc.runner), Serial: "test"}
			id, e := a.ReadIdentity(context.Background())
			if e != nil {
				t.Fatal(e)
			}
			a.Identity = id
			r := a.AppMemory(context.Background(), "org.example.game")
			if r.Status != tc.status {
				t.Fatalf("%+v", r)
			}
			if r.Status == "valid" {
				if r.PSS == nil || *r.PSS != 1<<20 {
					t.Fatalf("%+v", r)
				}
			} else if r.PSS != nil {
				t.Fatal("failure replaced with value")
			}
		})
	}
}

func TestExplicitProcessOwnership(t *testing.T) {
	text := "  *APP* UID 10123 ProcessRecord{abc 123:custom.worker/u0a123}\n    packageList={org.example.game}\n  *APP* UID 1000 ProcessRecord{def 44:system/u0s1000}\n    packageList={android.core}\n"
	v, e := ParseProcesses(text)
	if e != nil || len(v) != 2 || v[0].UID != 10123 || v[0].Packages[0] != "org.example.game" || v[1].UID != 1000 {
		t.Fatalf("%+v %v", v, e)
	}
	for _, s := range []string{"", strings.ReplaceAll(text, "packageList=", "unknown="), text + text} {
		if _, e := ParseProcesses(s); e == nil {
			t.Fatalf("accepted missing/duplicate ownership")
		}
	}
	if n, e := androidUID("u10a123"); e != nil || n != 1010123 {
		t.Fatalf("%d %v", n, e)
	}
}

func TestPersistentProcessBoundaries(t *testing.T) {
	app := "  *APP* UID 10123 ProcessRecord{abc 123:custom.worker/u0a123}\n    packageList={org.example.game}\n"
	persistent := "  *PERS* UID 1001 ProcessRecord{def 44:system.worker/1001}\n    packageList={org.example.service}\n"
	for _, tc := range []struct {
		name, text string
		pids, uids []int
		packages   []string
	}{
		{"app_then_persistent", app + persistent, []int{123, 44}, []int{10123, 1001}, []string{"org.example.game", "org.example.service"}},
		{"persistent_then_app", persistent + app, []int{44, 123}, []int{1001, 10123}, []string{"org.example.service", "org.example.game"}},
		{"persistent_only_crlf", strings.ReplaceAll(persistent, "\n", "\r\n"), []int{44}, []int{1001}, []string{"org.example.service"}},
		{"consecutive_persistent", persistent + strings.ReplaceAll(app, "*APP*", "*PERS*"), []int{44, 123}, []int{1001, 10123}, []string{"org.example.service", "org.example.game"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseProcesses("ACTIVITY MANAGER RUNNING PROCESSES\n  All known processes:\n" + tc.text)
			if err != nil || len(got) != len(tc.pids) {
				t.Fatal(got, err)
			}
			for i, p := range got {
				if p.PID != tc.pids[i] || p.UID != tc.uids[i] || len(p.Packages) != 1 || p.Packages[0] != tc.packages[i] {
					t.Fatal("程序邊界或明確套件歸屬錯誤", got)
				}
			}
		})
	}
	for _, tc := range []struct{ name, text string }{
		{"missing_app_owner", strings.ReplaceAll(app, "packageList=", "unknown=") + persistent},
		{"missing_persistent_owner", app + strings.ReplaceAll(persistent, "packageList=", "unknown=")},
		{"duplicate_owner", app + persistent + "    packageList={org.example.other}\n"},
		{"duplicate_pid", app + strings.ReplaceAll(persistent, "44:", "123:")},
		{"malformed_record", app + "  *PERS* UID 1001 ProcessRecord{broken}\n    packageList={org.example.service}\n"},
		{"invalid_pid", app + strings.ReplaceAll(persistent, "44:", "0:")},
		{"invalid_uid", app + strings.ReplaceAll(persistent, "/1001}", "/unknown}")},
		{"invalid_package", app + strings.ReplaceAll(persistent, "org.example.service", "invalid package")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := ParseProcesses(tc.text); err == nil {
				t.Fatal("不應接受無法核對的程序歸屬", got)
			}
		})
	}
}

func TestProcessStartHandlesParentheses(t *testing.T) {
	f := make([]string, 20)
	for i := range f {
		f[i] = "0"
	}
	f[0] = "S"
	f[19] = "34567"
	s := "123 (worker (name)) " + strings.Join(f, " ")
	v, e := ProcessStart(s, 123, 10123)
	if e != nil || v != "10123/123/34567" {
		t.Fatalf("%s %v", v, e)
	}
	for _, p := range []int{0, 124} {
		if _, e := ProcessStart(s, p, 10123); e == nil {
			t.Fatal(fmt.Sprint(p))
		}
	}
	if _, e := ProcessStart("123 (worker) S 0", 123, 10123); e == nil {
		t.Fatal("accepted incomplete stat")
	}
}

func TestCompositeUIDUsesProcessIdentityAndRejectsConflicts(t *testing.T) {
	for _, tc := range []struct {
		token string
		uid   int
	}{
		{"u0a591i1", 99001}, {"u0a40i2", 99002}, {"u10a273i19", 1099019},
		{"u0a591i-9000", 90000}, {"u0s1000i-1", 98999}, {"u0a1i999", 99999},
		{"u0i1", 99001}, {"2147483647", 2147483647},
	} {
		text := fmt.Sprintf(" *APP* UID %d ProcessRecord{abc 123:isolated.worker/%s}\n packageList={org.example.game}\n", tc.uid, tc.token)
		p, err := ParseProcesses(text)
		if err != nil || len(p) != 1 || p[0].UID != tc.uid {
			t.Fatal(tc, p, err)
		}
		if _, err := ParseProcesses(strings.Replace(text, fmt.Sprintf("UID %d ", tc.uid), "UID 10591 ", 1)); err == nil {
			t.Fatal("接受套件 UID 冒充程序 UID", tc)
		}
	}
	for _, token := range []string{"u0a591i-9001", "u0a591i1000", "u0i1i1", "u0a99999i1", "u21474a99999", "2147483648", "+1000", "u0a1i+1", "u0a1i", "u999999999999999999a1"} {
		if _, err := androidUID(token); err == nil {
			t.Fatal("未拒絕無效 UID", token)
		}
	}
}

type identityFaultRunner struct {
	command string
	err     error
	processRunner
}

func (f *identityFaultRunner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	if args[len(args)-1] == f.command {
		return []byte("0"), f.err
	}
	return f.processRunner.Run(ctx, path, args, in, limit)
}
func TestIdentityQueryFailureIsNotMisreportedAsUnbooted(t *testing.T) {
	for _, cmd := range []string{"'getprop' 'sys.boot_completed'", "'getprop' 'ro.serialno'", "'cat' '/proc/sys/kernel/random/boot_id'"} {
		for _, cause := range []error{context.Canceled, context.DeadlineExceeded, errors.New("指定連線不存在")} {
			f := &identityFaultRunner{command: cmd, err: cause}
			a := Android{Client: adb.New("fake-only", f), Serial: "test"}
			_, err := a.ReadIdentity(context.Background())
			if !errors.Is(err, cause) || strings.Contains(err.Error(), "尚未完成開機") {
				t.Fatal(cmd, err)
			}
		}
	}
	a := Android{Client: adb.New("fake-only", &identityFaultRunner{command: "'getprop' 'sys.boot_completed'"}), Serial: "test"}
	if _, err := a.ReadIdentity(context.Background()); err == nil || !strings.Contains(err.Error(), "尚未完成開機") {
		t.Fatal(err)
	}
}
