package device

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

type Identity struct {
	ID, Boot, Session, Serial string
	User                      int
}
type Android struct {
	Client   *adb.Client
	Serial   string
	Identity Identity
}

var bootIdentity = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (a *Android) ReadIdentity(ctx context.Context) (Identity, error) {
	var v Identity
	v.Serial = a.Serial
	get := func(args ...string) (string, error) {
		b, e := a.Client.Shell(ctx, a.Serial, args...)
		return strings.TrimSpace(string(b)), e
	}
	ready, e := get("getprop", "sys.boot_completed")
	if e != nil {
		return v, fmt.Errorf("查詢 Android 開機狀態失敗：%w", e)
	}
	if ready != "1" {
		return v, fmt.Errorf("Android 尚未完成開機")
	}
	serial, e := get("getprop", "ro.serialno")
	if e != nil {
		return v, fmt.Errorf("查詢裝置識別失敗：%w", e)
	}
	if serial == "" || len(serial) > 256 || strings.EqualFold(serial, "unknown") || strings.ContainsAny(serial, " \t\r\n\x00") {
		return v, fmt.Errorf("無法可靠識別裝置")
	}
	boot, e := get("cat", "/proc/sys/kernel/random/boot_id")
	if e != nil {
		return v, fmt.Errorf("查詢開機識別失敗：%w", e)
	}
	if !bootIdentity.MatchString(boot) || boot == "00000000-0000-0000-0000-000000000000" {
		return v, fmt.Errorf("缺少開機識別")
	}
	u, e := get("am", "get-current-user")
	if e != nil {
		return v, e
	}
	user, e := strconv.Atoi(u)
	if e != nil || user < 0 {
		return v, fmt.Errorf("無法識別目前使用者")
	}
	hash := sha256.Sum256([]byte(serial))
	v.ID = hex.EncodeToString(hash[:16])
	v.Boot = boot
	v.User = user
	v.Session = a.Identity.Session
	return v, nil
}
func (a *Android) Verify(ctx context.Context) error {
	v, e := a.ReadIdentity(ctx)
	if e != nil {
		return e
	}
	if v.ID != a.Identity.ID || v.Boot != a.Identity.Boot || v.User != a.Identity.User {
		return fmt.Errorf("裝置或使用者已變更，請重新連線")
	}
	return nil
}

var foreground = regexp.MustCompile(`(?:mResumedActivity|topResumedActivity|ResumedActivity):?\s*.*?\bu(\d+)\s+([A-Za-z][A-Za-z0-9_.]*)/`)

func Foreground(s string, user int) (map[string]bool, bool) {
	out := map[string]bool{}
	for _, line := range strings.Split(s, "\n") {
		if !strings.Contains(line, "ResumedActivity") {
			continue
		}
		m := foreground.FindStringSubmatch(line)
		if m == nil {
			return nil, false
		}
		u, e := strconv.Atoi(m[1])
		if e != nil || u != user || !adb.Package(m[2]) {
			return nil, false
		}
		out[m[2]] = true
	}
	return out, len(out) > 0
}
func (a *Android) Foreground(ctx context.Context) (map[string]bool, error) {
	b, e := a.Client.Shell(ctx, a.Serial, "dumpsys", "activity", "activities")
	if e != nil {
		return nil, e
	}
	v, ok := Foreground(string(b), a.Identity.User)
	if !ok {
		return nil, fmt.Errorf("前景資訊不明，多視窗能力未確認")
	}
	return v, nil
}

type Package struct {
	Name, Install                                string
	UID                                          int
	System, Shared, Installed, Hidden, Suspended bool
	Enabled                                      int
	Installation                                 playstore.Installation
}

var uidLine = regexp.MustCompile(`(?m)^\s*userId=(\d+)\s*$`)
var codePath = regexp.MustCompile(`(?m)^\s*codePath=(\S+)\s*$`)
var firstInstall = regexp.MustCompile(`(?m)^\s*firstInstallTime=(.+)$`)
var updateIdentity = regexp.MustCompile(`(?m)^\s*(?:versionCode=\d+[^\r\n]*|lastUpdateTime=[^\r\n]+)`)

func ParsePackage(text, pkg string, user int) (Package, error) {
	v := Package{Name: pkg, Enabled: -1}
	if !strings.Contains(text, "Package ["+pkg+"]") {
		return v, fmt.Errorf("找不到指定套件")
	}
	u := uidLine.FindStringSubmatch(text)
	p := codePath.FindStringSubmatch(text)
	f := firstInstall.FindStringSubmatch(text)
	if u == nil || p == nil || f == nil {
		return v, fmt.Errorf("套件身分不完整")
	}
	n, e := strconv.Atoi(u[1])
	if e != nil {
		return v, e
	}
	v.UID = n
	flags := regexp.MustCompile(`(?m)^\s*flags=\[([^\r\n]*)\]`).FindStringSubmatch(text)
	if flags == nil {
		return v, fmt.Errorf("缺少系統套件旗標")
	}
	for _, flag := range strings.Fields(flags[1]) {
		if flag == "SYSTEM" || flag == "UPDATED_SYSTEM_APP" {
			v.System = true
		}
	}
	v.Shared = strings.Contains(text, "sharedUser=") || strings.Contains(text, "sharedUserId=")
	re := regexp.MustCompile(fmt.Sprintf(`(?m)^\s*User %d: ([^\r\n]+)`, user))
	m := re.FindStringSubmatch(text)
	if m == nil {
		return v, fmt.Errorf("缺少目標使用者狀態")
	}
	fields := strings.Fields(m[1])
	for _, name := range []string{"installed", "hidden", "suspended"} {
		if !strings.Contains(" "+m[1]+" ", " "+name+"=true ") && !strings.Contains(" "+m[1]+" ", " "+name+"=false ") {
			return v, fmt.Errorf("缺少套件狀態：%s", name)
		}
	}
	enabled := false
	for _, field := range fields {
		switch field {
		case "installed=true":
			v.Installed = true
		case "hidden=true":
			v.Hidden = true
		case "suspended=true":
			v.Suspended = true
		}
		if strings.HasPrefix(field, "enabled=") {
			v.Enabled, e = strconv.Atoi(strings.TrimPrefix(field, "enabled="))
			if e != nil {
				return v, e
			}
			enabled = true
		}
	}
	if !enabled {
		return v, fmt.Errorf("缺少 enabled 原值")
	}
	h := sha256.Sum256([]byte(pkg + "\n" + p[1] + "\n" + f[1] + "\n" + u[1] + "\n" + strings.Join(updateIdentity.FindAllString(text, -1), "\n")))
	v.Install = hex.EncodeToString(h[:])
	v.Installation = playstore.Installation{CodePath: p[1], FirstInstallTime: strings.TrimSpace(f[1]), UID: n}
	for _, line := range updateIdentity.FindAllString(text, -1) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "versionCode=") {
			v.Installation.Version = strings.TrimPrefix(line, "versionCode=")
		} else {
			v.Installation.LastUpdateTime = strings.TrimPrefix(line, "lastUpdateTime=")
		}
	}
	return v, nil
}
func (a *Android) Package(ctx context.Context, pkg string) (Package, error) {
	if !adb.Package(pkg) {
		return Package{}, fmt.Errorf("套件名稱無效")
	}
	b, e := a.Client.Shell(ctx, a.Serial, "dumpsys", "package", pkg)
	if e != nil {
		return Package{}, e
	}
	return ParsePackage(string(b), pkg, a.Identity.User)
}

type StoreBackend struct{ Android *Android }

func (b StoreBackend) Inspect(ctx context.Context) (playstore.State, error) {
	ctx = adb.WithPriority(ctx, adb.Safety)
	a := b.Android
	if e := a.Verify(ctx); e != nil {
		return playstore.State{}, fmt.Errorf("核對商店裝置身分：%w", e)
	}
	p, e := a.Package(ctx, playstore.Package)
	if e != nil {
		return playstore.State{}, fmt.Errorf("核對商店套件狀態：%w", e)
	}
	fg, e := a.Foreground(ctx)
	if e != nil {
		return playstore.State{}, fmt.Errorf("核對商店前景狀態：%w", e)
	}
	if e := a.Client.PackageManagerHelp(ctx, a.Serial); e != nil {
		return playstore.State{}, fmt.Errorf("核對商店還原能力：%w", e)
	}
	return playstore.State{Device: a.Identity.ID, Session: a.Identity.Session, User: a.Identity.User, Install: p.Install, Enabled: p.Enabled, Installed: p.Installed, Hidden: p.Hidden, Suspended: p.Suspended, Usable: p.Installed && !p.Hidden && !p.Suspended && (p.Enabled == 0 || p.Enabled == 1), ForegroundKnown: true, Foreground: fg[playstore.Package], DefaultSupported: true, Installation: p.Installation}, nil
}
func (b StoreBackend) Set(ctx context.Context, state int) error {
	ctx = adb.WithPriority(ctx, adb.Safety)
	if e := b.Android.Verify(ctx); e != nil {
		return e
	}
	command := ""
	switch state {
	case 0:
		command = "default-state"
	case 1:
		command = "enable"
	case 3:
		command = "disable-user"
	default:
		return fmt.Errorf("拒絕不支援的商店原值")
	}
	_, e := b.Android.Client.Shell(ctx, b.Android.Serial, "pm", command, "--user", strconv.Itoa(b.Android.Identity.User), playstore.Package)
	return e
}
