package automation

import (
	"testing"
	"time"
)

func TestSafety(t *testing.T) {
	now := time.Now()
	v := Evidence{Session: "one", Package: "org.test", Valid: true, ForegroundKnown: true, Allowed: true, PSS: 200, Threshold: 100}
	e := New()
	e.Armed = true
	for i := 0; i <= 6; i++ {
		v.At = now.Add(time.Duration(i) * 5 * time.Second)
		ok, _ := e.Check(v, v.At, 5*time.Second, false)
		if ok != (i == 6) {
			t.Fatal(i, ok)
		}
	}
	e.Record(v.Package, v.At)
	if ok, _ := e.Check(v, v.At, 5*time.Second, false); ok {
		t.Fatal("忽略冷卻")
	}
	e = New()
	e.Armed = true
	v.Protected = true
	for i := 0; i < 20; i++ {
		v.At = now.Add(time.Duration(i) * 5 * time.Second)
		if ok, _ := e.Check(v, v.At, 5*time.Second, false); ok {
			t.Fatal("停止保護遊戲")
		}
	}
}
func TestGapAndObservation(t *testing.T) {
	e := New()
	n := time.Now()
	v := Evidence{Session: "one", Package: "org.test", At: n, Valid: true, ForegroundKnown: true, Allowed: true, PSS: 2, Threshold: 1}
	for i := 0; i < 10; i++ {
		v.At = n.Add(time.Duration(i) * 10 * time.Second)
		if ok, _ := e.Check(v, v.At, 5*time.Second, false); ok {
			t.Fatal("觀察模式不得執行")
		}
	}
	e.Armed = true
	v.At = n.Add(3 * time.Minute)
	if ok, _ := e.Check(v, v.At, 5*time.Second, false); ok {
		t.Fatal("缺口未重計")
	}
}

func TestAttemptLimitsAndClockRollback(t *testing.T) {
	now := time.Now()
	p := Default()
	for _, tc := range []struct {
		name     string
		attempts []Attempt
		blocked  bool
	}{
		{"none", nil, false},
		{"same_app", []Attempt{{"org.test", now.Add(-9 * time.Minute)}}, true},
		{"device_interval", []Attempt{{"org.other", now.Add(-59 * time.Second)}}, true},
		{"window_limit", []Attempt{{"org.one", now.Add(-2 * time.Minute)}, {"org.two", now.Add(-3 * time.Minute)}, {"org.three", now.Add(-4 * time.Minute)}}, true},
		{"window_expired", []Attempt{{"org.test", now.Add(-10 * time.Minute)}}, false},
		{"future", []Attempt{{"org.other", now.Add(time.Second)}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if (Limit(tc.attempts, p, "org.test", now) != nil) != tc.blocked {
				t.Fatal(tc)
			}
		})
	}
}

func TestLowRAMFreshnessRecoveryAndMissingValues(t *testing.T) {
	now := time.Now()
	e := New()
	e.Armed = true
	v := Evidence{Session: "one", Package: "org.test", Valid: true, ForegroundKnown: true, Allowed: true, Total: 100, Available: 5}
	for i := 0; i <= 6; i++ {
		v.At = now.Add(time.Duration(i) * 5 * time.Second)
		ok, _ := e.Check(v, v.At, 5*time.Second, true)
		if ok != (i == 6) {
			t.Fatal(i, ok)
		}
	}
	v.At = v.At.Add(5 * time.Second)
	v.Available = 15
	if ok, _ := e.Check(v, v.At, 5*time.Second, true); ok {
		t.Fatal("recovered pressure still acted")
	}
	v.At = v.At.Add(5 * time.Second)
	v.Available = 5
	if ok, _ := e.Check(v, v.At, 5*time.Second, true); ok {
		t.Fatal("recovery did not reset streak")
	}
	v.Total = 0
	v.At = v.At.Add(5 * time.Second)
	if ok, _ := e.Check(v, v.At, 5*time.Second, true); ok {
		t.Fatal("missing total accepted")
	}
}
