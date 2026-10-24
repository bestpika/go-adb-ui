package device

import (
	"context"
	"fmt"
	"strconv"

	"github.com/bestpika/go-adb-ui/internal/appcontrol"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

type AppControlBackend struct {
	Android *Android
	Guard   func() error
}

func AppControlCritical(pkg string) bool {
	switch pkg {
	case "android", "com.google.android.gms", "com.google.android.gsf", "com.android.systemui", "com.android.settings", "com.android.phone", "com.android.permissioncontroller", "com.google.android.permissioncontroller":
		return true
	}
	return false
}

func (b AppControlBackend) Inspect(ctx context.Context, pkg string) (appcontrol.State, error) {
	var st appcontrol.State
	if b.Guard != nil {
		if e := b.Guard(); e != nil {
			return st, e
		}
	}
	a := b.Android
	if e := a.Verify(ctx); e != nil {
		return st, e
	}
	p, e := a.Package(ctx, pkg)
	if e != nil {
		return st, e
	}
	if p.Shared || !p.Installed || p.Hidden || p.Suspended || p.UID/100000 != a.Identity.User || p.UID%100000 < 10000 || p.UID%100000 > 19999 || p.Enabled < 0 || p.Enabled > 4 {
		return st, fmt.Errorf("App 不符合非核心、獨立 UID 或可核對狀態")
	}
	if AppControlCritical(pkg) || pkg == playstore.Package {
		return st, fmt.Errorf("核心套件不可變更；商店須使用專屬流程")
	}
	installed, e := a.Installed(ctx)
	if e != nil {
		return st, e
	}
	found := false
	for _, v := range installed {
		if v.Package == pkg {
			found = v.UID == p.UID
		}
		if v.Package != pkg && v.UID == p.UID {
			return st, fmt.Errorf("共用 UID 不可停用")
		}
	}
	if !found {
		return st, fmt.Errorf("套件 UID 無法核對")
	}
	home, e := a.Client.Shell(ctx, a.Serial, "cmd", "package", "resolve-activity", "--components", "--user", strconv.Itoa(a.Identity.User), "-a", "android.intent.action.MAIN", "-c", "android.intent.category.HOME")
	if e != nil {
		return st, e
	}
	ime, e := a.Client.Shell(ctx, a.Serial, "settings", "--user", strconv.Itoa(a.Identity.User), "get", "secure", "default_input_method")
	if e != nil {
		return st, e
	}
	for _, raw := range []string{string(home), string(ime)} {
		owner, err := componentPackage(raw)
		if err != nil {
			return st, err
		}
		if owner == pkg {
			return st, fmt.Errorf("桌面與輸入法不可停用")
		}
	}
	fg, e := a.Foreground(ctx)
	if e != nil || len(fg) == 0 {
		if e != nil {
			return st, e
		}
		return st, fmt.Errorf("前景無法核對")
	}
	if fg[pkg] {
		return st, fmt.Errorf("請先離開目標 App 的前景頁面")
	}
	if e = a.Client.PackageManagerHelp(ctx, a.Serial); e != nil {
		return st, e
	}
	return appcontrol.State{Device: a.Identity.ID, Session: a.Identity.Session, User: a.Identity.User, Install: p.Install, Enabled: p.Enabled}, nil
}
func (b AppControlBackend) Set(ctx context.Context, pkg string, value int) error {
	if b.Guard != nil {
		if e := b.Guard(); e != nil {
			return e
		}
	}
	if _, e := b.Inspect(ctx, pkg); e != nil {
		return e
	}
	command := map[int]string{0: "default-state", 1: "enable", 3: "disable-user"}[value]
	if command == "" {
		return fmt.Errorf("App 狀態不支援")
	}
	_, e := b.Android.Client.Shell(ctx, b.Android.Serial, "pm", command, "--user", strconv.Itoa(b.Android.Identity.User), pkg)
	return e
}
