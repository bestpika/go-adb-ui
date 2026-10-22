package device

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

func componentPackage(text string) (string, error) {
	s := strings.TrimSpace(text)
	if strings.ContainsAny(s, "\r\n\t ") || strings.Count(s, "/") != 1 {
		return "", fmt.Errorf("無法核對關鍵元件")
	}
	p, activity, _ := strings.Cut(s, "/")
	if !adb.Package(p) || activity == "" {
		return "", fmt.Errorf("關鍵元件格式未知")
	}
	return p, nil
}

// StopSafety treats missing capability as a refusal, not permission to stop.
func (a *Android) StopSafety(ctx context.Context, pkg string) (Package, map[string]bool, error) {
	var empty Package
	if e := a.Verify(ctx); e != nil {
		return empty, nil, e
	}
	p, e := a.Package(ctx, pkg)
	if e != nil {
		return empty, nil, e
	}
	if p.System || p.Shared || !p.Installed || p.Hidden || p.Suspended || p.UID < 10000 || p.UID >= 20000 || (p.Enabled != 0 && p.Enabled != 1) {
		return empty, nil, fmt.Errorf("非安全的非系統 App")
	}
	switch pkg {
	case "com.android.vending", "com.google.android.gms", "com.google.android.gsf", "com.android.systemui", "com.android.settings", "com.android.phone", "com.android.permissioncontroller", "com.google.android.permissioncontroller":
		return empty, nil, fmt.Errorf("關鍵套件不可停止")
	}
	installed, e := a.Installed(ctx)
	if e != nil {
		return empty, nil, e
	}
	found := false
	for _, item := range installed {
		if item.Package == pkg {
			found = item.UID%100000 == p.UID
		}
		if item.Package != pkg && item.UID%100000 == p.UID {
			return empty, nil, fmt.Errorf("共用 UID 不可停止")
		}
	}
	if !found {
		return empty, nil, fmt.Errorf("目前使用者套件身分不符")
	}
	for _, args := range [][]string{
		{"cmd", "package", "resolve-activity", "--brief", "--user", strconv.Itoa(a.Identity.User), "-a", "android.intent.action.MAIN", "-c", "android.intent.category.HOME"},
		{"settings", "--user", strconv.Itoa(a.Identity.User), "get", "secure", "default_input_method"},
	} {
		b, err := a.Client.Shell(ctx, a.Serial, args...)
		if err != nil {
			return empty, nil, err
		}
		critical, err := componentPackage(string(b))
		if err != nil {
			return empty, nil, err
		}
		if critical == pkg {
			return empty, nil, fmt.Errorf("桌面或輸入法不可停止")
		}
	}
	fg, e := a.Foreground(ctx)
	return p, fg, e
}
