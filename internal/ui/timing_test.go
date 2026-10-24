package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/app"
)

func TestFreshnessUsesQueryStartNotCompletion(t *testing.T) {
	now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		started         time.Time
		selected, valid bool
		want            string
	}{
		{time.Time{}, true, true, "尚無"},
		{now.Add(-10 * time.Second), true, true, "範圍內"},
		{now.Add(-10*time.Second - time.Nanosecond), true, true, "已過期"},
		{now.Add(-time.Second), false, true, "已停止"},
		{now.Add(-time.Second), true, false, "失敗／無效"},
		{now.Add(time.Second), true, true, "時間異常"},
	} {
		if got := freshness(now, tc.started, 5*time.Second, tc.selected, tc.valid); !strings.Contains(got, tc.want) {
			t.Fatal(got, tc.want)
		}
	}
}

func TestTimingTextSeparatesIntervalDurationAndBatchValidity(t *testing.T) {
	now := time.Now()
	timing := app.SamplingTiming{Started: now, Completed: now.Add(3 * time.Second), Interval: 20 * time.Second, Duration: 3 * time.Second, Skipped: 1, Status: "completed"}
	text := timingText("App", 10*time.Second, timing)
	for _, want := range []string{"設定 10s", "間隔 20s", "耗時 3s", "略過 1 輪", "各 App 狀態另列", "超過設定週期"} {
		if !strings.Contains(text, want) {
			t.Fatal(text, want)
		}
	}
	if got := timingText("App", 10*time.Second, app.SamplingTiming{Status: "running"}); !strings.Contains(got, "查詢中") || strings.Contains(got, "耗時 0s") {
		t.Fatal(got)
	}
	if got := timingText("App", 10*time.Second, app.SamplingTiming{Interval: 10*time.Second + time.Millisecond}); strings.Contains(got, "超過設定週期") {
		t.Fatal("一般計時抖動不應標示降頻", got)
	}
}
