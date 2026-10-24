package app

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
)

type controlPackageRunner struct {
	base                          *featureRunner
	pkg, packageText, packageList string
	writes                        int
	deny                          bool
}

func (r *controlPackageRunner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	if len(args) == 4 && args[2] == "shell" {
		cmd := args[3]
		if cmd == "'dumpsys' 'package' '"+r.pkg+"'" {
			return []byte(r.packageText), nil
		}
		if cmd == "'pm' 'list' 'packages' '-U' '--user' '0'" {
			return []byte(r.packageList), nil
		}
		if r.pkg == "org.foreground" && cmd == "'dumpsys' 'activity' 'activities'" {
			return []byte("mResumedActivity: ActivityRecord{abc u0 org.foreground/.Main t1}"), nil
		}
		if strings.HasPrefix(cmd, "'pm' 'disable-user'") || strings.HasPrefix(cmd, "'pm' 'enable'") || strings.HasPrefix(cmd, "'pm' 'default-state'") {
			r.writes++
			if r.deny {
				return nil, fmt.Errorf("SecurityException: 系統拒絕變更")
			}
		}
	}
	return r.base.Run(ctx, path, args, in, limit)
}

func TestSystemAppControlKeepsCoreAndSharedUIDGuards(t *testing.T) {
	a, base := featureFixture(t)
	a.mu.Lock()
	id := a.views["one"].Identity
	a.mu.Unlock()
	for _, mode := range []string{"android", "com.google.android.gms", "com.google.android.gsf", "com.android.systemui", "com.android.settings", "com.android.phone", "com.android.permissioncontroller", "com.google.android.permissioncontroller", "com.android.vending", "core-uid", "shared", "same-uid", "hidden", "suspended", "cross-user", "org.foreground"} {
		t.Run(mode, func(t *testing.T) {
			pkg, uid, extra, hidden, suspended := mode, 10123, "", false, false
			switch mode {
			case "core-uid":
				pkg, uid = "org.example.game", 1000
			case "cross-user":
				pkg, uid = "org.example.game", 1010123
			case "shared":
				pkg, extra = "org.example.game", " sharedUserId=android.uid.shared\n"
			case "same-uid", "hidden", "suspended":
				pkg = "org.example.game"
				hidden, suspended = mode == "hidden", mode == "suspended"
			}
			r := &controlPackageRunner{base: base, pkg: pkg,
				packageText: fmt.Sprintf("Package [%s] (123):\n userId=%d\n codePath=/system/app/test\n firstInstallTime=2026-01-01\n flags=[ SYSTEM ]\n%s User 0: installed=true hidden=%t suspended=%t enabled=0\n", pkg, uid, extra, hidden, suspended),
				packageList: fmt.Sprintf("package:%s uid:%d\n", pkg, uid)}
			if mode == "same-uid" {
				r.packageList += fmt.Sprintf("package:org.example.second uid:%d\n", uid)
			}
			b := device.AppControlBackend{Android: &device.Android{Client: adb.New("fixture-only", r), Serial: "one", Identity: id}}
			if err := b.Set(context.Background(), pkg, 3); err == nil || r.writes != 0 {
				t.Fatal("核心、共用 UID 或不可核對狀態不可派發", err, r.writes)
			}
		})
	}
}

func TestSystemAppAndroidDenialHasNoFallback(t *testing.T) {
	a, base := featureFixture(t)
	a.mu.Lock()
	id := a.views["one"].Identity
	a.mu.Unlock()
	r := &controlPackageRunner{base: base, pkg: "org.example.game", deny: true,
		packageText: "Package [org.example.game] (123):\n userId=10123\n codePath=/system/app/test\n firstInstallTime=2026-01-01\n flags=[ SYSTEM ]\n User 0: installed=true hidden=false suspended=false enabled=0\n",
		packageList: "package:org.example.game uid:10123\n"}
	b := device.AppControlBackend{Android: &device.Android{Client: adb.New("fixture-only", r), Serial: "one", Identity: id}}
	if err := b.Set(context.Background(), r.pkg, 3); err == nil || !strings.Contains(err.Error(), "系統拒絕變更") || r.writes != 1 {
		t.Fatal("保留 Android 拒絕原因，不重送或改用其他變更", err, r.writes)
	}
	base.base.mu.Lock()
	defer base.base.mu.Unlock()
	if len(base.base.unexpected) != 0 {
		t.Fatal("不得以 root、卸載或其他命令繞過", base.base.unexpected)
	}
}

type controlCriticalRunner struct {
	base      *featureRunner
	home, ime string
}

func (r controlCriticalRunner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	if len(args) == 4 && args[2] == "shell" {
		if strings.Contains(args[3], "resolve-activity") {
			if !strings.Contains(args[3], "'--components'") {
				return []byte("unexpected resolver format"), nil
			}
			return []byte(r.home), nil
		}
		if strings.Contains(args[3], "default_input_method") {
			return []byte(r.ime), nil
		}
	}
	out, err := r.base.Run(ctx, path, args, in, limit)
	if len(args) == 4 && strings.HasPrefix(args[3], "'dumpsys' 'package'") {
		out = []byte(strings.Replace(string(out), "flags=[ HAS_CODE", "flags=[ SYSTEM HAS_CODE", 1))
	}
	return out, err
}

func TestAppControlRejectsUnverifiedCriticalComponentsBeforeAnyWrite(t *testing.T) {
	a, r := featureFixture(t)
	a.mu.Lock()
	id := a.views["one"].Identity
	a.mu.Unlock()
	for _, tc := range []struct {
		name, home, ime string
		valid           bool
	}{
		{"valid", "org.launcher/.Home", "org.ime/.Input", true},
		{"invalid_owner", "garbage/.Home", "org.ime/.Input", false},
		{"missing_activity", "org.launcher/", "org.ime/.Input", false},
		{"extra_output", "error text\norg.launcher/.Home", "org.ime/.Input", false},
		{"invalid_ime", "org.launcher/.Home", "org.ime/", false},
		{"target_is_home", "org.example.game/.Home", "org.ime/.Input", false},
		{"target_is_ime", "org.launcher/.Home", "org.example.game/.Input", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := &device.Android{Client: adb.New("fixture-only", controlCriticalRunner{r, tc.home, tc.ime}), Serial: "one", Identity: id}
			b := device.AppControlBackend{Android: target}
			if tc.valid {
				if _, err := b.Inspect(context.Background(), "org.example.game"); err != nil {
					t.Fatal(err)
				}
				return
			}
			if err := b.Set(context.Background(), "org.example.game", 3); err == nil {
				t.Fatal("unverified critical component allowed state change")
			}
			r.mu.Lock()
			defer r.mu.Unlock()
			if len(r.writes) != 0 {
				t.Fatal("sent a state change before critical component verification")
			}
		})
	}
}
