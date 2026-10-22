package automation

import (
	"strings"
	"testing"
	"time"
)

func clockEvidence(at time.Time) Evidence {
	return Evidence{Session: "connection-one", Package: "org.example.game", At: at, Valid: true, ForegroundKnown: true, Allowed: true, PSS: 200, Threshold: 100, Total: 1000, Available: 50}
}

func TestControlledClockStreakInterruptions(t *testing.T) {
	for _, low := range []bool{false, true} {
		for _, fault := range []string{"invalid", "foreground", "unknown", "protected", "session", "stale", "future", "gap", "threshold"} {
			name := "app/"
			if low {
				name = "low/"
			}
			t.Run(name+fault, func(t *testing.T) {
				base := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
				e := New()
				e.Armed = true
				for _, seconds := range []int{0, 10, 20} {
					v := clockEvidence(base.Add(time.Duration(seconds) * time.Second))
					if ok, why := e.Check(v, v.At, 10*time.Second, low); ok {
						t.Fatal("acted before sustain", why)
					}
				}
				now := base.Add(30 * time.Second)
				v := clockEvidence(now)
				switch fault {
				case "invalid":
					v.Valid = false
				case "foreground":
					v.Foreground = true
				case "unknown":
					v.ForegroundKnown = false
				case "protected":
					v.Protected = true
				case "session":
					v.Session = "connection-two"
				case "stale":
					v.At = now.Add(-20*time.Second - time.Nanosecond)
				case "future":
					v.At = now.Add(time.Nanosecond)
				case "gap":
					now = base.Add(41 * time.Second)
					v.At = now
				case "threshold":
					v.PSS = v.Threshold
					v.Available = 100 // Exactly 10% is not below the threshold.
				}
				if ok, why := e.Check(v, now, 10*time.Second, low); ok {
					t.Fatal("interruption kept an executable streak", why)
				}
				for _, seconds := range []int{10, 20, 30, 40} {
					next := clockEvidence(now.Add(time.Duration(seconds) * time.Second))
					if fault == "session" {
						next.Session = "connection-two"
					}
					ok, why := e.Check(next, next.At, 10*time.Second, low)
					// A valid session/gap sample starts a fresh streak at now;
					// invalid evidence starts it at the first later valid sample.
					want := seconds >= 40 || ((fault == "session" || fault == "gap") && seconds >= 30)
					if ok != want {
						t.Fatalf("after=%ds ok=%v want=%v reason=%s", seconds, ok, want, why)
					}
				}
			})
		}
	}
}

func TestControlledClockDuplicatesRollbackAndForwardJump(t *testing.T) {
	base := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
	e := New()
	e.Armed = true
	v := clockEvidence(base)
	for i := 0; i < 100; i++ {
		if ok, _ := e.Check(v, base, 10*time.Second, false); ok {
			t.Fatal("duplicate sample counted as sustained evidence")
		}
	}
	for _, seconds := range []int{10, 20, 30} {
		v = clockEvidence(base.Add(time.Duration(seconds) * time.Second))
		ok, _ := e.Check(v, v.At, 10*time.Second, false)
		if ok != (seconds == 30) {
			t.Fatal("sustain boundary incorrect", seconds, ok)
		}
	}
	v = clockEvidence(base.Add(29 * time.Second))
	if ok, why := e.Check(v, v.At, 10*time.Second, false); ok || e.Armed || !strings.Contains(why, "時間倒退") {
		t.Fatal("rollback did not revoke authorization", ok, why, e.Armed)
	}
	e.Armed = true // Represents a new explicit authorization, not automatic resume.
	v = clockEvidence(base.Add(24 * time.Hour))
	if ok, _ := e.Check(v, v.At, 10*time.Second, false); ok {
		t.Fatal("forward jump reused old streak")
	}
	for _, seconds := range []int{10, 20, 30} {
		next := clockEvidence(v.At.Add(time.Duration(seconds) * time.Second))
		ok, _ := e.Check(next, next.At, 10*time.Second, false)
		if ok != (seconds == 30) {
			t.Fatal("fresh evidence after jump incorrect", seconds, ok)
		}
	}
	e.Restore([]Attempt{{Package: "org.other", At: v.At.Add(time.Hour)}})
	next := clockEvidence(v.At.Add(40 * time.Second))
	if ok, why := e.Check(next, next.At, 10*time.Second, false); ok || e.Armed || !strings.Contains(why, "稽核時間") {
		t.Fatal("future durable attempt did not revoke", ok, why, e.Armed)
	}
}
