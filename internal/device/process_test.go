package device

import (
	"context"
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
	change, shared, denied bool
	stats                  int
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
		return []byte(" *APP* UID 10123 ProcessRecord{abc 123:custom.worker/u0a123}\n  packageList={org.example.game}"), nil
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
