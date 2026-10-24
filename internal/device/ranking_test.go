package device

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/memory"
)

func TestGroupRankingDoesNotGuessOrDoubleCount(t *testing.T) {
	process := func(pid, uid int, pkg string) AppProcess {
		return AppProcess{PID: pid, UID: uid, Start: "verified", Name: "not.the.package", Packages: []string{pkg}}
	}
	one, two := process(1, 10123, "org.example.one"), process(2, 10123, "org.example.one")
	shared := process(3, 10124, "org.example.shared")
	other := process(4, 1010123, "org.example.other")
	before := []AppProcess{one, two, shared, other}
	installed := []Installed{{"org.example.one", 10123}, {"org.example.shared", 10124}, {"org.example.shared2", 10124}}
	raw := []memory.Process{{PID: 1, PSS: 100}, {PID: 2, PSS: 200}, {PID: 3, PSS: 400}, {PID: 4, PSS: 500}, {PID: 99, PSS: 50, Name: "org.example.one"}}
	groups, err := groupRanking(raw, before, before, installed, 0)
	if err != nil || len(groups) != 4 {
		t.Fatal(groups, err)
	}
	var total int64
	for _, g := range groups {
		total += g.PSS
		if g.Package == "org.example.one" && (g.PSS != 300 || len(g.Processes) != 2 || g.Status != "valid") {
			t.Fatal(g)
		}
		if g.Status == "shared_uid" && g.PSS != 400 {
			t.Fatal(g)
		}
	}
	if total != 1250 {
		t.Fatal("重複或遺失", total)
	}
	after := append([]AppProcess(nil), before...)
	after[1].Start = "reused"
	groups, err = groupRanking(raw, before, after, installed, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, g := range groups {
		if g.Package == "org.example.one" && (g.Status != "partial" || g.PSS != 100) {
			t.Fatal("重用 PID 被納入", g)
		}
	}
	if _, err := groupRanking(append(raw, raw[0]), before, before, installed, 0); err == nil {
		t.Fatal("重複 PID")
	}
}

func TestBatchRankStartsRejectsMalformedMarkersAndLeavesDeniedUnknown(t *testing.T) {
	p := []AppProcess{{PID: 123, UID: 10123}}
	for _, text := range []string{"", "bad", "__GO_ADB_STAT__:124\n", "__GO_ADB_STAT__:123\n__GO_ADB_STAT__:123\n"} {
		if err := parseRankStarts(text, p, map[int]int{123: 0}); err == nil {
			t.Fatal("接受無效標記", text)
		}
	}
	if err := parseRankStarts("__GO_ADB_STAT__:123\n\n", p, map[int]int{123: 0}); err != nil || p[0].Start != "" {
		t.Fatal(p, err)
	}
}

type batchStatsRunner struct {
	calls    int
	maxBatch int
}

func (f *batchStatsRunner) Run(_ context.Context, _ string, args []string, _ io.Reader, _ int) ([]byte, error) {
	f.calls++
	_, tail, ok := strings.Cut(args[len(args)-1], "'go-adb-stat' ")
	if !ok {
		return nil, fmt.Errorf("不是固定批次指令")
	}
	pids := strings.Fields(tail)
	f.maxBatch = max(f.maxBatch, len(pids))
	var b strings.Builder
	for _, pid := range pids {
		fmt.Fprintf(&b, "__GO_ADB_STAT__:%s\n\n", strings.Trim(pid, "'"))
	}
	return []byte(b.String()), nil
}

func TestRanking512ProcessesUsesSixteenBoundedRoundTrips(t *testing.T) {
	r := &batchStatsRunner{}
	a := Android{Client: adb.New("fake", r), Serial: "test"}
	var processes []AppProcess
	for i := 1; i <= 512; i++ {
		processes = append(processes, AppProcess{PID: i, UID: 10123})
	}
	if err := a.rankStarts(context.Background(), processes); err != nil {
		t.Fatal(err)
	}
	if r.calls != 16 || r.maxBatch != 32 {
		t.Fatal(r.calls, r.maxBatch)
	}
}

type rankRunner struct{ processRunner }

func (f *rankRunner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	if strings.Contains(args[len(args)-1], "'go-adb-stat'") {
		stat, err := f.processRunner.Run(ctx, path, []string{"shell", "'cat' '/proc/123/stat'"}, in, limit)
		if err != nil && !f.denied {
			return nil, err
		}
		return append([]byte("__GO_ADB_STAT__:123\n"), stat...), nil
	}
	if args[len(args)-1] == "'dumpsys' 'meminfo' '--oom'" {
		return []byte("Total PSS by OOM adjustment:\n 1,024K: Foreground\n 1,024K: not.the.package (pid 123)\nTotal PSS by category:\n"), nil
	}
	return f.processRunner.Run(ctx, path, args, in, limit)
}
func TestRankMemoryLifetimeChecksWithFakeADB(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		change, denied, persistent bool
		status                     string
	}{{"verified", false, false, false, "valid"}, {"reused", true, false, false, "unknown"}, {"permission", false, true, false, "unknown"}, {"persistent", false, false, true, "valid"}} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &rankRunner{processRunner{change: tc.change, denied: tc.denied, persistent: tc.persistent}}
			a := Android{Client: adb.New("never-real-adb", runner), Serial: "test"}
			id, err := a.ReadIdentity(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			a.Identity = id
			raw, groups, err := a.RankMemory(context.Background())
			if err != nil || len(raw) != 1 || len(groups) != 1 || groups[0].Status != tc.status {
				t.Fatal(groups, err)
			}
			if tc.status == "valid" && groups[0].Package != "org.example.game" {
				t.Fatal("從程序名稱猜測")
			}
		})
	}
}

type isolatedRankRunner struct{ rankRunner }

func (f *isolatedRankRunner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	cmd := args[len(args)-1]
	if strings.Contains(cmd, "'go-adb-stat'") {
		b, err := f.rankRunner.Run(ctx, path, args, in, limit)
		stat, _ := f.processRunner.Run(ctx, path, []string{"shell", "'cat' '/proc/123/stat'"}, in, limit)
		return append(b, []byte("\n__GO_ADB_STAT__:124\n"+strings.Replace(string(stat), "123 (", "124 (", 1)+"\n")...), err
	}
	if cmd == "'dumpsys' 'meminfo' '--oom'" {
		return []byte("Total PSS by OOM adjustment:\n 1,536K: Foreground\n 1,024K: main (pid 123)\n 512K: sandbox (pid 124)\nTotal PSS by category:\n"), nil
	}
	b, err := f.rankRunner.Run(ctx, path, args, in, limit)
	if cmd == "'dumpsys' 'activity' 'processes'" {
		b = append(b, []byte("\n *APP* UID 99001 ProcessRecord{def 124:sandbox/u0a591i1}\n packageList={org.example.isolated}\n")...)
	}
	return b, err
}

func TestUnrelatedIsolatedProcessDoesNotBreakPSSOrBecomePackageUID(t *testing.T) {
	f := &isolatedRankRunner{}
	a := Android{Client: adb.New("fake-only", f), Serial: "test"}
	id, err := a.ReadIdentity(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	a.Identity = id
	raw, groups, err := a.RankMemory(context.Background())
	if err != nil || len(raw) != 2 || len(groups) != 2 {
		t.Fatal(groups, err)
	}
	for _, g := range groups {
		if g.Package == "org.example.game" && (g.PSS != 1<<20 || g.Status != "valid") {
			t.Fatal(g)
		}
		if g.UID == 99001 && (g.Package != "" || g.Status != "unknown" || g.PSS != 512*1024) {
			t.Fatal("隔離程序被算給套件", g)
		}
	}
	if reading := a.AppMemory(context.Background(), "org.example.game"); reading.Status != "valid" || reading.PSS == nil || *reading.PSS != 1<<20 {
		t.Fatal(reading)
	}
}
