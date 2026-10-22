package device

import (
	"context"
	"io"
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

type rankRunner struct{ processRunner }

func (f *rankRunner) Run(ctx context.Context, path string, args []string, in io.Reader, limit int) ([]byte, error) {
	if args[len(args)-1] == "'dumpsys' 'meminfo'" {
		return []byte("Total PSS by process:\n 1,024K: not.the.package (pid 123)\nTotal PSS by OOM adjustment:\n"), nil
	}
	return f.processRunner.Run(ctx, path, args, in, limit)
}
func TestRankMemoryLifetimeChecksWithFakeADB(t *testing.T) {
	for _, tc := range []struct {
		name           string
		change, denied bool
		status         string
	}{{"verified", false, false, "valid"}, {"reused", true, false, "unknown"}, {"permission", false, true, "unknown"}} {
		t.Run(tc.name, func(t *testing.T) {
			runner := &rankRunner{processRunner{change: tc.change, denied: tc.denied}}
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
