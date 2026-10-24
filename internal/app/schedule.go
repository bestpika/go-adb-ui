package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
)

// A lane never overlaps itself or replays missed ticks. Other lanes share the
// same ADB scheduler, so parallel producers cannot exceed command limits.
func periodic(ctx context.Context, period time.Duration, run func(), skipped func(uint64)) {
	periodicRefresh(ctx, period, run, skipped, nil)
}

func periodicRefresh(ctx context.Context, period time.Duration, run func(), skipped func(uint64), refresh <-chan struct{}) {
	next := time.Now()
	for ctx.Err() == nil {
		run()
		var n uint64
		next, n = nextSlot(next, time.Now(), period)
		if n > 0 {
			skipped(n)
		}
		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case <-refresh:
			timer.Stop()
			next = time.Now()
		}
	}
}

func (a *Application) refreshRanking(serial string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	w, ok := a.workers[serial]
	if !ok || w.ctx.Err() != nil || w.rankRefresh == nil {
		return fmt.Errorf("請先手動開始監測，再更新用量")
	}
	select {
	case w.rankRefresh <- struct{}{}:
	default:
	}
	return nil
}

func nextSlot(previous, now time.Time, period time.Duration) (time.Time, uint64) {
	next := previous.Add(period)
	if next.After(now) {
		return next, 0
	}
	n := uint64(now.Sub(next)/period) + 1
	return next.Add(time.Duration(n) * period), n
}

type SamplingTiming struct {
	Started, Completed time.Time
	Interval, Duration time.Duration
	Skipped            uint64
	Status             string
}

func (t SamplingTiming) begin(at time.Time) SamplingTiming {
	if !t.Started.IsZero() && at.After(t.Started) {
		t.Interval = at.Sub(t.Started)
	} else {
		t.Interval = 0
	}
	t.Started, t.Completed, t.Duration, t.Status = at, time.Time{}, 0, "running"
	return t
}

func laneTiming(v *View, lane string) *SamplingTiming {
	switch lane {
	case "overview":
		return &v.OverviewTiming
	case "apps":
		return &v.AppTiming
	case "ranking":
		return &v.RankingTiming
	}
	return nil
}

func (a *Application) beginTiming(android *device.Android, lane string, at time.Time) {
	a.changeTiming(android, lane, func(t *SamplingTiming) { *t = t.begin(at) })
}

func (a *Application) updateTiming(android *device.Android, lane, status string, completed time.Time) {
	a.changeTiming(android, lane, func(t *SamplingTiming) {
		t.Completed, t.Status = completed, status
		if !t.Started.IsZero() && !completed.Before(t.Started) {
			t.Duration = completed.Sub(t.Started)
		}
	})
}

func (a *Application) changeTiming(android *device.Android, lane string, change func(*SamplingTiming)) {
	a.mu.Lock()
	if a.workers[android.Serial].android == android {
		v := a.views[android.Serial]
		if t := laneTiming(&v, lane); t != nil {
			change(t)
		}
		a.views[android.Serial] = v
	}
	a.mu.Unlock()
	a.publish()
}
func (a *Application) skipped(android *device.Android, lane string, n uint64) {
	a.changeTiming(android, lane, func(t *SamplingTiming) { t.Skipped += n })
}
