package automation

import "github.com/bestpika/go-adb-ui/internal/config"

func FromSafety(s config.Safety) Policy {
	return Policy{Low: float64(s.LowPercent) / 100, Recover: float64(s.RecoverPercent) / 100, Sustain: config.Period(s.SustainSeconds), MinSamples: s.MinSamples, Cooldown: config.Period(s.CooldownSeconds), Interval: config.Period(s.IntervalSeconds), Window: config.Period(s.WindowSeconds), MaxAttempts: s.MaxAttempts}
}
