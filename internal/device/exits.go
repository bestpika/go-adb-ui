package device

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

type Exit struct {
	PID, UID, Reason          int
	Timestamp, Process, Label string
}
type ExitReading struct {
	At             time.Time
	Status, Detail string
	Entries        []Exit
}

var exitHeader = regexp.MustCompile(`^Historical Process Exit for uid=(\d+)$`)
var exitReason = regexp.MustCompile(`^(\d+) \(([^\r\n]+)\)$`)

// Device timestamps lack a timezone: preserve them as device-local text and do not
// automatically associate historical records with this game session or reused PID.
func ParseExits(text, pkg string, user int) ([]Exit, error) {
	if !adb.Package(pkg) || user < 0 || !strings.Contains(text, "ACTIVITY MANAGER PROCESS EXIT INFO") {
		return nil, fmt.Errorf("退出原因格式或能力不支援")
	}
	var entries []Exit
	packageOK, sectionOK := false, false
	var fields map[string]string
	flush := func() error {
		if fields == nil {
			return nil
		}
		defer func() { fields = nil }()
		if !sectionOK {
			return nil
		}
		pid, e := strconv.Atoi(fields["pid"])
		uid, e2 := strconv.Atoi(fields["packageUid"])
		u, e3 := strconv.Atoi(fields["user"])
		r := exitReason.FindStringSubmatch(fields["reason"])
		if e != nil || e2 != nil || e3 != nil || pid <= 0 || uid < 0 || uid/100000 != user || u != user || len(r) != 3 || fields["timestamp"] == "" || fields["process"] == "" {
			return fmt.Errorf("退出紀錄身分或欄位未知")
		}
		reason, e := strconv.Atoi(r[1])
		if e != nil || reason < 0 {
			return fmt.Errorf("退出原因無效")
		}
		entries = append(entries, Exit{pid, uid, reason, fields["timestamp"], fields["process"], r[2]})
		if len(entries) > 256 {
			return fmt.Errorf("退出紀錄超過限制")
		}
		return nil
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "package: ") {
			if e := flush(); e != nil {
				return nil, e
			}
			packageOK = strings.TrimPrefix(line, "package: ") == pkg
			sectionOK = false
			continue
		}
		if m := exitHeader.FindStringSubmatch(line); m != nil {
			if e := flush(); e != nil {
				return nil, e
			}
			uid, e := strconv.Atoi(m[1])
			sectionOK = packageOK && e == nil && uid/100000 == user
			continue
		}
		if strings.HasPrefix(line, "ApplicationExitInfo ") {
			if e := flush(); e != nil {
				return nil, e
			}
			if sectionOK {
				fields = map[string]string{}
			}
			continue
		}
		if fields != nil {
			k, v, ok := strings.Cut(line, "=")
			if ok {
				if _, duplicate := fields[k]; duplicate {
					return nil, fmt.Errorf("退出欄位重複")
				}
				fields[k] = v
			}
		}
	}
	if e := flush(); e != nil {
		return nil, e
	}
	return entries, nil
}
func (a *Android) ExitInfo(ctx context.Context, pkg string) ExitReading {
	r := ExitReading{At: time.Now(), Status: "unavailable"}
	fail := func(e error) ExitReading { r.Detail = e.Error(); r.Entries = nil; return r }
	if !adb.Package(pkg) {
		return fail(fmt.Errorf("套件名稱無效"))
	}
	if e := a.Verify(ctx); e != nil {
		return fail(e)
	}
	b, e := a.Client.Shell(ctx, a.Serial, "getprop", "ro.build.version.sdk")
	if e != nil {
		return fail(e)
	}
	sdk, e := strconv.Atoi(strings.TrimSpace(string(b)))
	if e != nil || sdk < 30 {
		return fail(fmt.Errorf("未達 Android 11 或版本未知，不提供此退出原因來源；保留程序觀察與手動標記"))
	}
	p, e := a.Package(ctx, pkg)
	if e != nil || !p.Installed {
		return fail(fmt.Errorf("套件安裝身分不明"))
	}
	b, e = a.Client.Shell(ctx, a.Serial, "dumpsys", "activity", "exit-info", pkg)
	if e != nil {
		return fail(e)
	}
	r.Entries, e = ParseExits(string(b), pkg, a.Identity.User)
	if e != nil {
		return fail(e)
	}
	for _, v := range r.Entries {
		if v.UID != p.UID {
			return fail(fmt.Errorf("退出紀錄與目前套件 UID 不符"))
		}
	}
	if e = a.Verify(ctx); e != nil {
		return fail(e)
	}
	r.Status = "available"
	r.Detail = "Android 歷史退出原因，非本次廣告或遊戲重啟的因果判定；時間為裝置當地時間"
	return r
}
