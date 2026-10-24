package automation

import (
	"fmt"
	"time"
)

type Policy struct {
	Low, Recover                        float64
	Sustain, Cooldown, Interval, Window time.Duration
	MinSamples, MaxAttempts             int
}

func Default() Policy {
	return Policy{Low: .10, Recover: .15, Sustain: 30 * time.Second, Cooldown: 10 * time.Minute, Interval: time.Minute, Window: 10 * time.Minute, MinSamples: 3, MaxAttempts: 3}
}
func (p Policy) Validate() error {
	if p.Low <= 0 || p.Recover <= p.Low || p.Recover > 1 || p.Sustain < time.Second || p.Cooldown < time.Second || p.Interval < time.Second || p.Window < time.Second || p.MinSamples < 3 || p.MaxAttempts < 1 {
		return fmt.Errorf("規則設定無效")
	}
	return nil
}

type Evidence struct {
	Session, Package                                                                    string
	User                                                                                int
	At                                                                                  time.Time
	PSS, Threshold, Available, Total                                                    int64
	Valid, ForegroundKnown, Foreground, Allowed, System, Critical, SharedUID, Protected bool
}
type Attempt struct {
	Package string
	At      time.Time
}
type streak struct {
	start, last time.Time
	n           int
	session     string
}
type Engine struct {
	Policy   Policy
	Armed    bool
	lastNow  time.Time
	state    map[string]streak
	attempts []Attempt
	pressure bool
}

func New() *Engine                           { return &Engine{Policy: Default(), state: map[string]streak{}} }
func (e *Engine) Reset()                     { e.Armed = false; e.state = map[string]streak{}; e.pressure = false }
func (e *Engine) Restore(attempts []Attempt) { e.attempts = append([]Attempt(nil), attempts...) }
func (e *Engine) Record(pkg string, now time.Time) {
	e.attempts = append(e.attempts, Attempt{pkg, now})
	e.state = map[string]streak{}
}

// Limit is also used immediately before dispatch, excluding the current prepared event.
func Limit(attempts []Attempt, p Policy, pkg string, now time.Time) error {
	if err := p.Validate(); err != nil {
		return err
	}
	count := 0
	for _, a := range attempts {
		if a.At.After(now) {
			return fmt.Errorf("近期稽核時間不可信")
		}
		age := now.Sub(a.At)
		if age < p.Cooldown && a.Package == pkg {
			return fmt.Errorf("App 冷卻中")
		}
		if age < p.Interval {
			return fmt.Errorf("裝置間隔中")
		}
		if age < p.Window {
			count++
		}
	}
	if count >= p.MaxAttempts {
		return fmt.Errorf("裝置達限次")
	}
	return nil
}
func (e *Engine) Check(v Evidence, now time.Time, period time.Duration, low bool) (bool, string) {
	if err := e.Policy.Validate(); err != nil {
		return false, err.Error()
	}
	if period <= 0 {
		return false, "採樣週期無效"
	}
	if !e.lastNow.IsZero() && now.Before(e.lastNow) {
		e.Reset()
		e.lastNow = now
		return false, "系統時間倒退"
	}
	e.lastNow = now
	key := fmt.Sprintf("%s/%t", v.Package, low)
	fail := func(reason string) (bool, string) { delete(e.state, key); return false, reason }
	if !v.Valid || v.At.After(now) || now.Sub(v.At) > 2*period {
		return fail("資料無效或過期")
	}
	if v.Session == "" || !v.ForegroundKnown || v.Foreground || !v.Allowed || v.System || v.Critical || v.SharedUID || v.Protected {
		return fail("身分或保護檢查阻擋")
	}
	matched := false
	if low {
		if v.Total <= 0 || v.Available < 0 || v.Available > v.Total {
			return fail("缺少有效可用量")
		}
		ratio := float64(v.Available) / float64(v.Total)
		if ratio >= e.Policy.Recover {
			e.pressure = false
		}
		if ratio < e.Policy.Low {
			e.pressure = true
		}
		matched = e.pressure && ratio < e.Policy.Low
	} else {
		matched = v.Threshold > 0 && v.PSS > v.Threshold
	}
	if !matched {
		return fail("未達門檻")
	}
	s := e.state[key]
	if s.session != v.Session || s.last.IsZero() || v.At.Sub(s.last) > 2*period || v.At.Before(s.last) {
		s = streak{start: v.At, session: v.Session}
	}
	if v.At.After(s.last) {
		s.n++
		s.last = v.At
	}
	e.state[key] = s
	if s.n < e.Policy.MinSamples || v.At.Sub(s.start) < e.Policy.Sustain {
		return false, "條件持續時間或樣本不足"
	}
	count := 0
	var kept []Attempt
	for _, a := range e.attempts {
		if a.At.After(now) {
			e.Reset()
			return false, "近期稽核時間不可信"
		}
		if now.Sub(a.At) < e.Policy.Cooldown && a.Package == v.Package {
			return false, "App 冷卻中"
		}
		if now.Sub(a.At) < e.Policy.Interval {
			return false, "裝置間隔中"
		}
		if now.Sub(a.At) < e.Policy.Window {
			count++
		}
		if now.Sub(a.At) < max(e.Policy.Window, e.Policy.Cooldown) {
			kept = append(kept, a)
		}
	}
	e.attempts = kept
	if count >= e.Policy.MaxAttempts {
		return false, "裝置達限次"
	}
	if !e.Armed {
		return false, "觀察模式：條件符合"
	}
	return true, "條件符合，仍須執行器重新檢查"
}
