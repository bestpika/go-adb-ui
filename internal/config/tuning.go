package config

import (
	"fmt"
	"time"
)

type Safety struct {
	LowPercent, RecoverPercent                                   int
	SustainSeconds, MinSamples                                   int
	CooldownSeconds, IntervalSeconds, WindowSeconds, MaxAttempts int
}

func DefaultSafety() Safety {
	return Safety{10, 15, 30, 3, 600, 60, 600, 3}
}

func (s Safety) Validate() error {
	if s.LowPercent < 1 || s.RecoverPercent > 100 || s.RecoverPercent <= s.LowPercent || s.SustainSeconds < 30 || s.SustainSeconds > 3600 || s.MinSamples < 3 || s.MinSamples > 100 || s.CooldownSeconds < 60 || s.CooldownSeconds > 86400 || s.IntervalSeconds < 5 || s.IntervalSeconds > 3600 || s.WindowSeconds < 60 || s.WindowSeconds > 86400 || s.MaxAttempts < 1 || s.MaxAttempts > 10 {
		return fmt.Errorf("安全參數超出範圍：低 RAM 1～99%%、恢復值較高且不超過 100%%；持續 30～3600 秒、3～100 筆；冷卻 60～86400 秒、間隔 5～3600 秒、限次區間 60～86400 秒、1～10 次")
	}
	return nil
}

// Tuning exposes only adjustable numeric settings, never authorizations or identity maps.
type Tuning struct {
	OverviewSeconds, RankingSeconds, AppSeconds int
	RetentionDays                               int
	HistoryMiB, APKMiB                          int64
	APKSeconds                                  int
	Safety                                      Safety
}

func (s Settings) Tuning() Tuning {
	return Tuning{s.OverviewSeconds, s.RankingSeconds, s.AppSeconds, s.RetentionDays, s.HistoryBytes >> 20, s.APKBytes >> 20, s.APKSeconds, s.Safety}
}

func (s Settings) WithTuning(t Tuning) (Settings, error) {
	// Check before multiplying untrusted integers.
	if t.HistoryMiB < 16 || t.HistoryMiB > 1048576 || t.APKMiB < 1 || t.APKMiB > 2048 {
		return s, fmt.Errorf("歷史容量須為 16～1048576 MiB；APK 上限須為 1～2048 MiB")
	}
	s.OverviewSeconds, s.RankingSeconds, s.AppSeconds = t.OverviewSeconds, t.RankingSeconds, t.AppSeconds
	s.RetentionDays, s.HistoryBytes = t.RetentionDays, t.HistoryMiB<<20
	s.APKBytes, s.APKSeconds, s.Safety = t.APKMiB<<20, t.APKSeconds, t.Safety
	return s, s.Validate()
}

func (s Settings) AttemptWindow() time.Duration {
	return Period(max(s.Safety.CooldownSeconds, s.Safety.IntervalSeconds, s.Safety.WindowSeconds))
}
