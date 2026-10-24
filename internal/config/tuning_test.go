package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTuningValidationAndLegacy(t *testing.T) {
	s := Default()
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Tuning){
		func(t *Tuning) { t.HistoryMiB = 1 << 62 }, func(t *Tuning) { t.HistoryMiB = -1 },
		func(t *Tuning) { t.AppSeconds = 3601 }, func(t *Tuning) { t.Safety.RecoverPercent = t.Safety.LowPercent },
		func(t *Tuning) { t.Safety.MinSamples = 2 }, func(t *Tuning) { t.Safety.MaxAttempts = 11 },
	} {
		x := s.Tuning()
		mutate(&x)
		if _, err := s.WithTuning(x); err == nil {
			t.Fatal("accepted", x)
		}
	}
	x := s.Tuning()
	x.Safety.CooldownSeconds = 86400
	next, err := s.WithTuning(x)
	if err != nil || next.AttemptWindow() != 24*time.Hour {
		t.Fatal(next, err)
	}
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(p, []byte(`{"Dark":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	legacy, err := Load(p)
	if err != nil || legacy.Safety != DefaultSafety() {
		t.Fatal(legacy, err)
	}
}
