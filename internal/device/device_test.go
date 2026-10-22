package device

import "testing"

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
