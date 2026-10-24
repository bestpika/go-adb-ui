package app

import (
	"context"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
)

func TestNextSlotDropsBacklog(t *testing.T) {
	start := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		elapsed, next time.Duration
		skipped       uint64
	}{
		{time.Second, 5 * time.Second, 0},
		{5 * time.Second, 10 * time.Second, 1},
		{16 * time.Second, 20 * time.Second, 3},
	} {
		next, skipped := nextSlot(start, start.Add(tc.elapsed), 5*time.Second)
		if !next.Equal(start.Add(tc.next)) || skipped != tc.skipped {
			t.Fatal(next, skipped)
		}
	}
}

func TestSamplingTimingUsesStartsAndResetsInFlight(t *testing.T) {
	start := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	timing := SamplingTiming{}.begin(start)
	if timing.Interval != 0 || timing.Status != "running" || !timing.Completed.IsZero() {
		t.Fatal(timing)
	}
	timing.Completed, timing.Duration, timing.Status, timing.Skipped = start.Add(8*time.Second), 8*time.Second, "valid", 1
	timing = timing.begin(start.Add(10 * time.Second))
	if timing.Interval != 10*time.Second || timing.Duration != 0 || !timing.Completed.IsZero() || timing.Skipped != 1 {
		t.Fatal(timing)
	}
	if timing.begin(start.Add(-time.Hour)).Interval != 0 {
		t.Fatal("時間倒退不可顯示負間隔")
	}
}

func TestTimingLanesAndObsoleteWorker(t *testing.T) {
	d := &device.Android{Serial: "fixture"}
	a := &Application{views: map[string]View{d.Serial: {}}, workers: map[string]worker{d.Serial: {android: d}}, Updates: make(chan Snapshot, 1)}
	start := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	a.beginTiming(d, "overview", start)
	a.updateTiming(d, "overview", "valid", start.Add(time.Second))
	a.beginTiming(d, "ranking", start)
	a.updateTiming(d, "ranking", "error", start.Add(35*time.Second))
	a.skipped(d, "ranking", 1)
	a.beginTiming(d, "ranking", start.Add(60*time.Second))
	v := a.views[d.Serial]
	if v.OverviewTiming.Duration != time.Second || v.OverviewTiming.Status != "valid" || v.RankingTiming.Interval != time.Minute || v.RankingTiming.Skipped != 1 || v.AppTiming.Status != "" {
		t.Fatal(v)
	}
	// A completed old connection cannot mutate the new connection's timing.
	a.workers[d.Serial] = worker{android: &device.Android{Serial: d.Serial}}
	a.updateTiming(d, "ranking", "valid", start.Add(time.Minute))
	a.skipped(d, "ranking", 100)
	if a.views[d.Serial].RankingTiming != v.RankingTiming {
		t.Fatal("舊連線污染計時")
	}
}
func TestPeriodicCancellationDoesNotReplay(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	count := 0
	periodic(ctx, time.Hour, func() { count++; cancel() }, func(uint64) { t.Error("不應有缺口") })
	if count != 1 {
		t.Fatal(count)
	}
}

func TestManualRankingRefreshCoalescesWithoutOverlap(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	refresh := make(chan struct{}, 1)
	a := &Application{workers: map[string]worker{"fixture": {ctx: ctx, rankRefresh: refresh}}}
	if err := a.refreshRanking("missing"); err == nil {
		t.Fatal("未監測時不可自行啟動排行")
	}
	started, release, done := make(chan struct{}, 3), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		periodicRefresh(ctx, time.Hour, func() {
			started <- struct{}{}
			select {
			case <-release:
			case <-ctx.Done():
			}
		}, func(uint64) { t.Error("不應有排程缺口") }, refresh)
	}()
	waitStart := func() {
		t.Helper()
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("排行未立即啟動")
		}
	}
	waitStart()
	for range 20 {
		if err := a.refreshRanking("fixture"); err != nil {
			t.Fatal(err)
		}
	}
	if len(refresh) != 1 || len(started) != 0 {
		t.Fatal("手動刷新不可重疊，且只能合併保留一次")
	}
	release <- struct{}{}
	waitStart()
	if len(refresh) != 0 {
		t.Fatal("下一輪應消耗合併的刷新請求")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("取消後未結束排行")
	}
	if len(started) != 0 {
		t.Fatal("取消後不得補送積壓刷新")
	}
}
