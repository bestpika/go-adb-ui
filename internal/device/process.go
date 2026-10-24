package device

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/memory"
)

type Installed struct {
	Package string
	UID     int
}

func ParseInstalled(text string, user int) ([]Installed, error) {
	var out []Installed
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(text), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 2 || !strings.HasPrefix(f[0], "package:") || !strings.HasPrefix(f[1], "uid:") {
			return nil, fmt.Errorf("套件清單格式不支援")
		}
		pkg := strings.TrimPrefix(f[0], "package:")
		uid, e := strconv.Atoi(strings.TrimPrefix(f[1], "uid:"))
		if e != nil || uid < 0 || uid/100000 != user || (!adb.Package(pkg) && pkg != "android") || seen[pkg] {
			return nil, fmt.Errorf("套件清單使用者或身分不明")
		}
		seen[pkg] = true
		out = append(out, Installed{pkg, uid})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Package < out[j].Package })
	return out, nil
}

func (a *Android) Installed(ctx context.Context) ([]Installed, error) {
	b, e := a.Client.Shell(ctx, a.Serial, "pm", "list", "packages", "-U", "--user", strconv.Itoa(a.Identity.User))
	if e != nil {
		return nil, e
	}
	return ParseInstalled(string(b), a.Identity.User)
}

type AppProcess struct {
	PID, UID    int
	Name, Start string
	Packages    []string
	PSS         int64
}

var processRecord = regexp.MustCompile(`^\s*\*(?:APP|PERS)\*\s+UID\s+(\d+)\s+ProcessRecord\{\S+\s+(\d+):([^/\s]+)/([^}\s]+)\}`)
var packageList = regexp.MustCompile(`^\s*packageList=\{([^}]*)\}\s*$`)
var processUID = regexp.MustCompile(`^u(\d+)([asi])(\d+)(?:i(-?\d+))?$`)

func androidUID(s string) (int, error) {
	if m := processUID.FindStringSubmatch(s); m != nil {
		u, e := strconv.Atoi(m[1])
		n, e2 := strconv.Atoi(m[3])
		if e != nil || e2 != nil || u > 21474 || n > 99999 {
			return 0, fmt.Errorf("UID 超出範圍")
		}
		switch m[2] {
		case "a":
			n += 10000
		case "i":
			n += 99000
		}
		if n >= 100000 {
			return 0, fmt.Errorf("UID 超出範圍")
		}
		if m[4] != "" {
			offset, err := strconv.Atoi(m[4])
			if err != nil || m[2] == "i" || offset < -9000 || offset > 999 {
				return 0, fmt.Errorf("隔離程序 UID 超出範圍")
			}
			// The a/s component belongs to the package, not the isolated process.
			n = 99000 + offset
		}
		if u*100000+n > 2147483647 {
			return 0, fmt.Errorf("UID 超出範圍")
		}
		return u*100000 + n, nil
	}
	n, e := strconv.Atoi(s)
	if e != nil || n < 0 || n > 2147483647 || s == "" || strings.Trim(s, "0123456789") != "" {
		return 0, fmt.Errorf("不支援的程序 UID")
	}
	return n, nil
}

// Only explicit packageList ownership is accepted; process names are not identities.
func ParseProcesses(text string) ([]AppProcess, error) {
	var out []AppProcess
	var current *AppProcess
	seen := map[int]bool{}
	flush := func() error {
		if current == nil {
			return nil
		}
		if len(current.Packages) == 0 || seen[current.PID] {
			return fmt.Errorf("程序套件歸屬缺失或重複")
		}
		seen[current.PID] = true
		out = append(out, *current)
		current = nil
		return nil
	}
	for _, line := range strings.Split(text, "\n") {
		header := strings.TrimSpace(line)
		if strings.HasPrefix(header, "*APP*") || strings.HasPrefix(header, "*PERS*") {
			if e := flush(); e != nil {
				return nil, e
			}
			m := processRecord.FindStringSubmatch(line)
			if m == nil {
				return nil, fmt.Errorf("程序紀錄格式不支援")
			}
			pid, e := strconv.Atoi(m[2])
			if e != nil || pid <= 0 {
				return nil, fmt.Errorf("PID 無效")
			}
			uid, e := androidUID(m[4])
			if e != nil {
				return nil, e
			}
			headerUID, e := androidUID(m[1])
			if e != nil || headerUID != uid {
				return nil, fmt.Errorf("程序 UID 證據不一致")
			}
			current = &AppProcess{PID: pid, UID: uid, Name: m[3]}
		} else if current != nil {
			if m := packageList.FindStringSubmatch(line); m != nil {
				if current.Packages != nil {
					return nil, fmt.Errorf("程序套件歸屬重複")
				}
				for _, p := range strings.Split(m[1], ",") {
					p = strings.TrimSpace(p)
					if !adb.Package(p) && p != "android" {
						return nil, fmt.Errorf("程序套件名稱無效")
					}
					current.Packages = append(current.Packages, p)
				}
			}
		}
	}
	if e := flush(); e != nil {
		return nil, e
	}
	// Empty output is a capability failure, not evidence that an App is stopped.
	if len(out) == 0 {
		return nil, fmt.Errorf("沒有可驗證的程序紀錄")
	}
	return out, nil
}

func ProcessStart(text string, pid, uid int) (string, error) {
	end := strings.LastIndex(text, ")")
	start := strings.Index(text, " (")
	if end < 0 || start < 0 || end <= start || strings.TrimSpace(text[:start]) != strconv.Itoa(pid) {
		return "", fmt.Errorf("程序生命週期格式無效")
	}
	f := strings.Fields(text[end+1:])
	if len(f) < 20 {
		return "", fmt.Errorf("缺少程序開始時間")
	}
	n, e := strconv.ParseUint(f[19], 10, 64)
	if e != nil || n == 0 {
		return "", fmt.Errorf("程序開始時間無效")
	}
	return fmt.Sprintf("%d/%d/%d", uid, pid, n), nil
}

type AppReading struct {
	Package, Status, Detail string
	Started, Completed      time.Time
	PSS                     *int64
	Processes               []AppProcess
}

func (a *Android) AppMemory(ctx context.Context, pkg string) AppReading {
	r := AppReading{Package: pkg, Started: time.Now(), Status: "unavailable"}
	fail := func(status string, e error) AppReading {
		r.Status = status
		r.Detail = e.Error()
		r.Completed = time.Now()
		r.PSS = nil
		return r
	}
	if !adb.Package(pkg) {
		return fail("invalid", fmt.Errorf("套件名稱無效"))
	}
	if e := a.Verify(ctx); e != nil {
		return fail("identity_changed", e)
	}
	installed, e := a.Installed(ctx)
	if e != nil {
		return fail("unsupported", e)
	}
	uid := -1
	for _, p := range installed {
		if p.Package == pkg {
			uid = p.UID
		}
	}
	if uid < 0 {
		return fail("not_installed", fmt.Errorf("目前使用者未安裝此套件"))
	}
	for _, p := range installed {
		if p.Package != pkg && p.UID == uid {
			return fail("shared_uid", fmt.Errorf("共用 UID，不重複計算 PSS"))
		}
	}
	readProcesses := func() ([]AppProcess, error) {
		b, e := a.Client.Shell(ctx, a.Serial, "dumpsys", "activity", "processes")
		if e != nil {
			return nil, e
		}
		return ParseProcesses(string(b))
	}
	processes, e := readProcesses()
	if e != nil {
		return fail("unsupported", e)
	}
	for _, p := range processes {
		owns := false
		for _, v := range p.Packages {
			if v == pkg {
				owns = true
			}
		}
		if !owns {
			if p.UID == uid {
				return fail("unknown_owner", fmt.Errorf("同 UID 有未歸屬指定套件的程序"))
			}
			continue
		}
		if p.UID != uid || len(p.Packages) != 1 {
			return fail("unknown_owner", fmt.Errorf("程序使用者或套件歸屬有歧義"))
		}
		r.Processes = append(r.Processes, p)
	}
	if len(r.Processes) == 0 {
		return fail("not_running", fmt.Errorf("未執行，不以 0 代替"))
	}
	if len(r.Processes) > 64 {
		return fail("limited", fmt.Errorf("程序數超過安全上限"))
	}
	start := func(p AppProcess) (string, error) {
		b, e := a.Client.Shell(ctx, a.Serial, "cat", fmt.Sprintf("/proc/%d/stat", p.PID))
		if e != nil {
			return "", e
		}
		return ProcessStart(string(b), p.PID, p.UID)
	}
	var total int64
	for i, p := range r.Processes {
		before, e := start(p)
		if e != nil {
			return fail("permission_or_lifecycle", e)
		}
		b, e := a.Client.Shell(ctx, a.Serial, "dumpsys", "meminfo", strconv.Itoa(p.PID))
		if e != nil {
			return fail("query_failed", e)
		}
		value, e := memory.AppPSS(string(b))
		if e != nil {
			return fail("parse_failed", e)
		}
		after, e := start(p)
		if e != nil || before != after {
			return fail("process_changed", fmt.Errorf("採樣期間程序生命週期改變"))
		}
		if value < 0 || value > (1<<60)-total {
			return fail("parse_failed", fmt.Errorf("PSS 數值超出範圍"))
		}
		total += value
		r.Processes[i].Start = before
		r.Processes[i].PSS = value
	}
	latest, e := readProcesses()
	if e != nil {
		return fail("query_failed", e)
	}
	count := 0
	for _, p := range latest {
		if p.UID == uid {
			count++
			found := false
			for _, old := range r.Processes {
				if p.PID == old.PID && p.UID == old.UID && len(p.Packages) == 1 && p.Packages[0] == pkg {
					token, e := start(p)
					if e == nil && token == old.Start {
						found = true
					}
				}
			}
			if !found {
				return fail("process_changed", fmt.Errorf("採樣前後程序集合改變"))
			}
		}
	}
	if count != len(r.Processes) {
		return fail("process_changed", fmt.Errorf("採樣前後程序數改變"))
	}
	if e := a.Verify(ctx); e != nil {
		return fail("identity_changed", e)
	}
	r.PSS = &total
	r.Status = "valid"
	r.Completed = time.Now()
	return r
}
