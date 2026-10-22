package device

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/memory"
)

type RankedApp struct {
	Key, Package, Status, Detail string
	UID, User                    int
	PSS                          int64
	Processes                    []AppProcess
}

// RankMemory brackets the shared meminfo query with explicit ownership and
// process lifetime evidence. Unverifiable PIDs remain separate, never guessed.
func (a *Android) RankMemory(ctx context.Context) ([]memory.Process, []RankedApp, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := a.Verify(ctx); err != nil {
		return nil, nil, err
	}
	installed, err := a.Installed(ctx)
	if err != nil {
		return nil, nil, err
	}
	read := func() ([]AppProcess, error) {
		b, e := a.Client.Shell(ctx, a.Serial, "dumpsys", "activity", "processes")
		if e != nil {
			return nil, e
		}
		return ParseProcesses(string(b))
	}
	before, err := read()
	if err != nil {
		return nil, nil, err
	}
	if len(before) > 512 {
		return nil, nil, fmt.Errorf("程序超過 512 筆，排行能力受限")
	}
	start := func(p AppProcess) string {
		b, e := a.Client.Shell(ctx, a.Serial, "cat", fmt.Sprintf("/proc/%d/stat", p.PID))
		if e != nil {
			return ""
		}
		s, _ := ProcessStart(string(b), p.PID, p.UID)
		return s
	}
	for i, p := range before {
		if p.UID/100000 == a.Identity.User {
			before[i].Start = start(p)
		}
	}
	b, err := a.Client.Shell(ctx, a.Serial, "dumpsys", "meminfo")
	if err != nil {
		return nil, nil, err
	}
	raw, err := memory.Ranking(string(b))
	if err != nil {
		return nil, nil, err
	}
	after, err := read()
	if err != nil {
		return nil, nil, err
	}
	if len(after) > 512 {
		return nil, nil, fmt.Errorf("程序超過安全上限")
	}
	for i, p := range after {
		if p.UID/100000 == a.Identity.User {
			after[i].Start = start(p)
		}
	}
	finalInstalled, err := a.Installed(ctx)
	if err != nil {
		return nil, nil, err
	}
	if len(finalInstalled) != len(installed) {
		return nil, nil, fmt.Errorf("排行期間套件清單變動")
	}
	for i, p := range installed {
		if finalInstalled[i] != p {
			return nil, nil, fmt.Errorf("排行期間套件身分變動")
		}
	}
	if err := a.Verify(ctx); err != nil {
		return nil, nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	groups, err := groupRanking(raw, before, after, installed, a.Identity.User)
	return raw, groups, err
}

func groupRanking(raw []memory.Process, before, after []AppProcess, installed []Installed, user int) ([]RankedApp, error) {
	bm, am := map[int]AppProcess{}, map[int]AppProcess{}
	for _, p := range before {
		bm[p.PID] = p
	}
	for _, p := range after {
		am[p.PID] = p
	}
	owners := map[int][]string{}
	for _, p := range installed {
		owners[p.UID] = append(owners[p.UID], p.Package)
	}
	groups := map[string]*RankedApp{}
	seen := map[int]bool{}
	for _, r := range raw {
		if seen[r.PID] || r.PSS < 0 {
			return nil, fmt.Errorf("排行 PID 重複或 PSS 無效")
		}
		seen[r.PID] = true
		p, exists := bm[r.PID]
		q, stable := am[r.PID]
		key, pkg, status, detail := fmt.Sprintf("unknown/%d", r.PID), "", "unknown", "歸屬或生命週期無法核對；不分配給套件"
		uid, u := -1, -1
		if exists && stable && p.UID == q.UID && p.Start != "" && p.Start == q.Start && p.UID/100000 == user && samePackages(p.Packages, q.Packages) {
			uid, u = p.UID, user
			valid := len(p.Packages) > 0
			for _, pkg := range p.Packages {
				found := false
				for _, o := range owners[uid] {
					if pkg == o {
						found = true
					}
				}
				valid = valid && found
			}
			if valid && len(owners[uid]) == 1 && len(p.Packages) == 1 {
				pkg = p.Packages[0]
				key = "app/" + pkg
				status = "valid"
				detail = "已核對 UID、套件清單與 PID 開始時間；非原子快照"
			} else if valid && len(owners[uid]) > 1 {
				key = fmt.Sprintf("uid/%d", uid)
				status = "shared_uid"
				detail = "共用 UID，只計算一次，不拆配至個別套件：" + strings.Join(owners[uid], ", ")
			}
		} else {
			p = AppProcess{PID: r.PID, UID: -1, Name: r.Name}
		}
		g := groups[key]
		if g == nil {
			g = &RankedApp{Key: key, Package: pkg, Status: status, Detail: detail, UID: uid, User: u}
			groups[key] = g
		}
		if r.PSS > (1<<60)-g.PSS {
			return nil, fmt.Errorf("排行 PSS 加總超出範圍")
		}
		p.PSS = r.PSS
		g.PSS += r.PSS
		g.Processes = append(g.Processes, p)
	}
	var out []RankedApp
	for _, g := range groups {
		if g.Status == "valid" {
			expected := 0
			for _, p := range after {
				if p.UID == g.UID {
					expected++
				}
			}
			if expected != len(g.Processes) {
				g.Status = "partial"
				g.Detail = "有同 UID 程序缺少可核對 PSS，只顯示已核對部分，不是完整 App 用量"
			}
		}
		sort.Slice(g.Processes, func(i, j int) bool { return g.Processes[i].PSS > g.Processes[j].PSS })
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].PSS == out[j].PSS {
			return out[i].Key < out[j].Key
		}
		return out[i].PSS > out[j].PSS
	})
	return out, nil
}

func samePackages(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	a = append([]string(nil), a...)
	b = append([]string(nil), b...)
	sort.Strings(a)
	sort.Strings(b)
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
