package device

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

func TestRootStatusIdentityAndMissing(t *testing.T) {
	text := "Pid:\t123\nUid:\t10123 10123 10123 10123\nVmRSS: 2048 kB\nVmSwap: 0 kB\n"
	r, err := ParseRootStatus(text, 123, 10123)
	if err != nil || r.RSS == nil || *r.RSS != 2<<20 || r.Swap == nil || *r.Swap != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = ParseRootStatus("Pid: 123\nUid: 10123 10123 10123 10123", 123, 10123)
	if err != nil || r.RSS != nil || r.Swap != nil {
		t.Fatal("missing was not nil")
	}
	for _, bad := range []string{
		strings.ReplaceAll(text, "Pid:\t123", "Pid: 124"), strings.ReplaceAll(text, "10123", "10124"),
		strings.ReplaceAll(text, "2048 kB", "-1 kB"), strings.ReplaceAll(text, "2048 kB", "2048 MB"), text + "VmRSS: 1 kB\n",
	} {
		if _, err := ParseRootStatus(bad, 123, 10123); err == nil {
			t.Fatal("accepted invalid root evidence")
		}
	}
	if a, b, c, err := ParseZRAM("4096 1024 2048 0 2048 0 0"); err != nil || a != 4096 || b != 1024 || c != 2048 {
		t.Fatal("zram units changed")
	}
	if _, _, _, err := ParseZRAM("4096 nope 2048 0 0 0 0"); err == nil {
		t.Fatal("invalid zram accepted")
	}
}

type rootRunner struct {
	processRunner
	denied, changed, badUID bool
	commands                []string
}

func (f *rootRunner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	cmd := args[len(args)-1]
	f.commands = append(f.commands, cmd)
	switch cmd {
	case "'su' '-c' 'id -u'":
		if f.denied {
			return nil, fmt.Errorf("not authorized")
		}
		return []byte("0\n"), nil
	case "'su' '-c' 'cat /proc/123/stat'":
		b, err := f.processRunner.Run(ctx, path, []string{"'cat' '/proc/123/stat'"}, in, limit)
		if f.changed {
			b = []byte(strings.TrimSuffix(string(b), "100") + "200")
		}
		return b, err
	case "'su' '-c' 'cat /proc/123/status'":
		uid := "10123"
		if f.badUID {
			uid = "10124"
		}
		return []byte("Pid: 123\nUid: " + strings.Repeat(uid+" ", 4) + "\nVmRSS: 2048 kB\nVmSwap: 10 kB"), nil
	case "'su' '-c' 'cat /sys/block/zram0/mm_stat'":
		return []byte("4096 1024 2048 0 0 0 0"), nil
	default:
		return f.processRunner.Run(ctx, path, args, in, limit)
	}
}
func TestRootMemoryFixedReadOnlyTemplates(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		denied, changed, badUID bool
		want                    string
	}{
		{"valid", false, false, false, "valid"}, {"denied", true, false, false, "unavailable"}, {"pid-reuse", false, true, false, "unavailable"}, {"wrong-uid", false, false, true, "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &rootRunner{denied: tc.denied, changed: tc.changed, badUID: tc.badUID}
			a := Android{Client: adb.New("never-real", f), Serial: "test"}
			id, err := a.ReadIdentity(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			a.Identity = id
			r := a.RootMemory(context.Background(), "org.example.game")
			if r.Status != tc.want {
				t.Fatalf("%+v", r)
			}
			if tc.want == "valid" && (len(r.Processes) != 1 || r.Processes[0].Swap == nil || *r.Processes[0].Swap != 10240 || r.ZRAMUsed == nil) {
				t.Fatalf("%+v", r)
			}
			if tc.want != "valid" && len(r.Processes) > 0 {
				t.Fatal("invalid process values retained")
			}
			for _, cmd := range f.commands {
				if strings.Contains(cmd, "'root'") || strings.Contains(cmd, "force-stop") || strings.Contains(cmd, "setprop") {
					t.Fatal("unexpected side effect")
				}
			}
		})
	}
}
