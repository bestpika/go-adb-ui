package device

import (
	"strings"
	"testing"
)

func TestForeground(t *testing.T) {
	s := "mResumedActivity: ActivityRecord{123 u0 org.one/.Main t1}\n topResumedActivity=ActivityRecord{234 u0 org.two/.Main t2}\n"
	v, ok := Foreground(s, 0)
	if !ok || len(v) != 2 {
		t.Fatal(v, ok)
	}
	if _, ok = Foreground(s, 10); ok {
		t.Fatal("跨使用者")
	}
	if _, ok = Foreground("mResumedActivity: unknown", 0); ok {
		t.Fatal("未知前景")
	}
}
func TestPackage(t *testing.T) {
	s := "Package [org.test] (123):\n userId=10001\n codePath=/data/app/example\n firstInstallTime=2026-01-01 10:00:00\n flags=[ HAS_CODE ALLOW_CLEAR_USER_DATA ]\n User 0: installed=true hidden=false suspended=false enabled=0\n"
	p, e := ParsePackage(s, "org.test", 0)
	if e != nil || p.System || p.Enabled != 0 || !p.Installed || p.Install == "" {
		t.Fatal(p, e)
	}
	if _, e = ParsePackage(s, "org.test", 10); e == nil {
		t.Fatal("未驗使用者")
	}
}

func TestPackageInstallationDetailsDoNotChangeHash(t *testing.T) {
	s := "Package [com.android.vending] (123):\n userId=10050\n codePath=/data/app/store\n firstInstallTime=2026-01-01\n versionCode=1 minSdk=26\n lastUpdateTime=2026-10-01\n flags=[ SYSTEM ]\n User 0: installed=true hidden=false suspended=false enabled=0\n"
	p, err := ParsePackage(s, "com.android.vending", 0)
	if err != nil || p.Installation.Version != "1 minSdk=26" || p.Installation.LastUpdateTime != "2026-10-01" || p.Installation.UID != 10050 || p.Installation.CodePath != "/data/app/store" || p.Installation.FirstInstallTime != "2026-01-01" {
		t.Fatal(p, err)
	}
	disabled, err := ParsePackage(strings.Replace(s, "enabled=0", "enabled=3", 1), "com.android.vending", 0)
	if err != nil || disabled.Install != p.Install || disabled.Installation != p.Installation {
		t.Fatal("啟停不可變更安裝證據", disabled, err)
	}
	updated, err := ParsePackage(strings.Replace(s, "versionCode=1", "versionCode=2", 1), "com.android.vending", 0)
	if err != nil || updated.Install == p.Install || updated.Installation.Version != "2 minSdk=26" {
		t.Fatal("更新應提供可讀差異", updated, err)
	}
}
