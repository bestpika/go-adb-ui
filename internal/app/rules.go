package app

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/automation"
	"github.com/bestpika/go-adb-ui/internal/config"
	"github.com/bestpika/go-adb-ui/internal/device"
)

// Authorization is connection-local and is never serialized to settings or SQLite.
type autoRuntime struct {
	mu           sync.Mutex
	engine       *automation.Engine
	mode         string
	generation   uint64
	evaluating   bool
	observations automation.Observations
}

func newAutoRuntime() *autoRuntime       { return &autoRuntime{engine: automation.New(), mode: "observe"} }
func (r *autoRuntime) reset(mode string) { r.engine.Reset(); r.mode = mode; r.generation++ }

func (a *Application) revokeAutomation(reason string) {
	a.mu.Lock()
	var runtimes []*autoRuntime
	for serial, w := range a.workers {
		if w.auto != nil {
			runtimes = append(runtimes, w.auto)
		}
		v := a.views[serial]
		v.AutomationMode, v.AutomationReason = "observe", reason
		a.views[serial] = v
	}
	a.mu.Unlock()
	for _, rt := range runtimes {
		rt.mu.Lock()
		rt.reset("observe")
		rt.mu.Unlock()
	}
}

func (a *Application) ruleCommand(c Command) error {
	target, parent, err := a.stopTarget(c.Serial)
	if err != nil {
		return err
	}
	a.mu.Lock()
	rt := a.workers[c.Serial].auto
	a.mu.Unlock()
	if rt == nil {
		return fmt.Errorf("規則工作階段尚未建立")
	}
	if c.Kind == "rule-mode" {
		if c.Text != "disabled" && c.Text != "observe" && c.Text != "armed" {
			return fmt.Errorf("規則模式無效")
		}
		if c.Text == "armed" && (!c.Confirmed || a.executor.Emergency.Load() || a.databaseFailed()) {
			return fmt.Errorf("啟用需要當次同意，且不可處於急停或救援模式")
		}
		if err = target.Verify(parent); err != nil {
			return err
		}
		rt.mu.Lock()
		a.mu.Lock()
		err = a.checkActionTargetLocked(target, c.actionProof)
		a.mu.Unlock()
		if err != nil {
			rt.mu.Unlock()
			return err
		}
		rt.reset(c.Text)
		rt.engine.Armed = c.Text == "armed"
		a.ruleStatus(target, c.Text, "模式已變更；連續條件重新計算，重連不保留停止授權")
		rt.mu.Unlock()
		return nil
	}
	if c.Kind != "rule-low" && !adb.Package(c.Package) {
		return fmt.Errorf("規則套件無效")
	}
	var threshold int64
	if c.Kind == "rule-threshold" {
		n, e := strconv.ParseInt(c.Text, 10, 64)
		if e != nil || n < 0 || n > 1048576 {
			return fmt.Errorf("門檻須為 0 至 1048576 MiB；0 表示移除此 App 門檻")
		}
		threshold = n << 20
	}
	// Adding an allow-list entry requires actual identity and critical-component checks.
	a.mu.Lock()
	wasAllowed := slices.Contains(a.settings.Rules[scope(target.Identity)].Allowed, c.Package)
	a.mu.Unlock()
	if c.Kind == "rule-allow" && !wasAllowed {
		ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Safety), 20*time.Second)
		defer cancel()
		if _, _, err = target.StopSafety(ctx, c.Package); err != nil {
			return err
		}
		if err = a.stopGuard(target, c.Package); err != nil {
			return err
		}
	}
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.reset("observe") // Editing any setting revokes the previous authorization.
	a.mu.Lock()
	key := scope(target.Identity)
	rules := a.settings.Rules[key]
	if rules.Thresholds == nil {
		rules.Thresholds = map[string]int64{}
	}
	switch c.Kind {
	case "rule-allow":
		rules.Allowed = toggleString(rules.Allowed, c.Package)
	case "rule-threshold":
		if threshold == 0 {
			delete(rules.Thresholds, c.Package)
		} else {
			rules.Thresholds[c.Package] = threshold
		}
	case "rule-low":
		rules.Low = !rules.Low
	}
	a.settings.Rules[key] = rules
	a.mu.Unlock()
	if err = a.save(); err != nil {
		return err
	}
	a.ruleStatus(target, "observe", "規則已保存，回到觀察模式；規則追蹤與手動追蹤各自保留")
	return nil
}

func (a *Application) ruleStatus(target *device.Android, mode, reason string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.views[target.Serial]
	if v.Identity != target.Identity {
		return
	}
	v.AutomationMode, v.AutomationReason = mode, reason
	a.views[target.Serial] = v
}

func (a *Application) recentAttempts(ctx context.Context, target *device.Android, exclude int64) ([]automation.Attempt, error) {
	if a.databaseFailed() {
		return nil, fmt.Errorf("稽核不可用")
	}
	a.mu.Lock()
	window := a.settings.AttemptWindow()
	a.mu.Unlock()
	events, err := a.db.RecentStops(ctx, target.Identity.ID, target.Identity.User, time.Now().Add(-window), exclude)
	if err != nil {
		a.databaseFault(err)
		return nil, err
	}
	out := make([]automation.Attempt, 0, len(events))
	for _, e := range events {
		if e.Result == "prepared" {
			return nil, fmt.Errorf("有尚未結案的停止稽核，不能判定是否曾送出；禁止自動停止，請檢查事件")
		}
		out = append(out, automation.Attempt{Package: e.Package, At: e.At})
	}
	return out, nil
}

func fresh(at, now time.Time, period time.Duration) bool {
	return !at.IsZero() && !at.After(now) && now.Sub(at) <= 2*period
}

// Evidence is copied directly from full-resolution sampler results, never chart/history data.
func ruleEvidence(v View, r device.AppReading, settings config.Settings, foreground map[string]bool, known, low bool, now time.Time) (automation.Evidence, time.Duration) {
	rules := settings.Rules[scope(v.Identity)]
	period := config.Period(settings.AppSeconds)
	e := automation.Evidence{Session: v.Identity.Session, User: v.Identity.User, Package: r.Package, At: r.Started, Valid: r.Status == "valid" && r.PSS != nil && fresh(r.Started, now, period), Allowed: slices.Contains(rules.Allowed, r.Package), ForegroundKnown: known, Foreground: foreground[r.Package], Protected: slices.Contains(settings.Protected[scope(v.Identity)], r.Package), Threshold: rules.Thresholds[r.Package]}
	if r.PSS != nil {
		e.PSS = *r.PSS
	}
	if low {
		period = config.Period(settings.OverviewSeconds)
		e.At = v.Started
		e.Valid = e.Valid && rules.Low && v.Error == "" && v.Overview.Available != nil && fresh(v.Started, now, period)
		e.Total = v.Overview.Total
		if v.Overview.Available != nil {
			e.Available = *v.Overview.Available
		}
	}
	return e, period
}

func (a *Application) ruleSnapshot(serial string) (View, config.Settings, *autoRuntime) {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := a.views[serial]
	s := a.settings
	// Settings maps are mutable; copy just the rule/protection data used by this evaluation.
	r := s.Rules[scope(v.Identity)]
	r.Allowed = append([]string(nil), r.Allowed...)
	thresholds := map[string]int64{}
	for p, n := range r.Thresholds {
		thresholds[p] = n
	}
	r.Thresholds = thresholds
	s.Rules = map[string]config.Rules{scope(v.Identity): r}
	s.Protected = map[string][]string{scope(v.Identity): append([]string(nil), s.Protected[scope(v.Identity)]...)}
	w := a.workers[serial]
	return v, s, w.auto
}

func (a *Application) evaluateRules(parent context.Context, target *device.Android) {
	v, settings, rt := a.ruleSnapshot(target.Serial)
	if rt == nil || v.Identity != target.Identity || parent.Err() != nil {
		return
	}
	rt.mu.Lock()
	if rt.evaluating {
		rt.mu.Unlock()
		return
	}
	rt.evaluating = true
	rt.mu.Unlock()
	defer func() { rt.mu.Lock(); rt.evaluating = false; rt.mu.Unlock() }()
	ctx, cancel := context.WithTimeout(adb.WithPriority(parent, adb.Safety), 20*time.Second)
	defer cancel()
	defer a.flushObservations(ctx, target, rt, false)
	if a.databaseFailed() || a.executor.Emergency.Load() {
		rt.mu.Lock()
		rt.reset("observe")
		rt.observations.Add(time.Now(), "", "safety", "急停或稽核故障；停止授權已解除")
		rt.mu.Unlock()
		a.ruleStatus(target, "observe", "急停或稽核故障；停止授權已解除")
		return
	}
	attempts, err := a.recentAttempts(ctx, target, 0)
	if err != nil {
		rt.mu.Lock()
		rt.reset("observe")
		rt.observations.Add(time.Now(), "", "safety", err.Error())
		rt.mu.Unlock()
		a.ruleStatus(target, "observe", err.Error())
		return
	}
	foreground, fgErr := target.Foreground(ctx)
	// Highest fresh PSS wins if several rules match; only one candidate is dispatched.
	apps := append([]device.AppReading(nil), v.Apps...)
	sort.SliceStable(apps, func(i, j int) bool { return apps[i].PSS != nil && (apps[j].PSS == nil || *apps[i].PSS > *apps[j].PSS) })
	rt.mu.Lock()
	if rt.mode == "disabled" {
		rt.observations.Add(time.Now(), "", "disabled", "已停用規則判斷")
		rt.mu.Unlock()
		a.ruleStatus(target, "disabled", "已停用規則判斷")
		return
	}
	rt.engine.Restore(attempts)
	rt.engine.Policy = automation.FromSafety(settings.Safety)
	mode, generation := rt.mode, rt.generation
	reason := "尚無規則候選，允許清單預設空白"
	var candidate *device.AppReading
	var selectedLow bool
	for _, reading := range apps {
		for _, low := range []bool{false, true} {
			e, period := ruleEvidence(v, reading, settings, foreground, fgErr == nil, low, time.Now())
			if low && !settings.Rules[scope(v.Identity)].Low {
				continue
			}
			ok, why := rt.engine.Check(e, time.Now(), period, low)
			rule := "app-pss"
			if low {
				rule = "low-ram"
			}
			rt.observations.Add(time.Now(), reading.Package, rule, why)
			reason = reading.Package + "：" + why
			if ok && candidate == nil {
				r := reading
				candidate, selectedLow = &r, low
			}
		}
	}
	if len(apps) == 0 {
		rt.observations.Add(time.Now(), "", "sampling", "尚無指定 App 採樣")
	}
	if !rt.engine.Armed && mode == "armed" {
		rt.reset("observe")
		mode = "observe"
	}
	rt.mu.Unlock()
	if candidate == nil {
		a.ruleStatus(target, mode, reason)
		return
	}
	pkg := candidate.Package
	guard := func(context.Context) error {
		rt.mu.Lock()
		allowed := rt.mode == "armed" && rt.generation == generation && rt.engine.Armed
		rt.mu.Unlock()
		if !allowed || a.executor.Emergency.Load() {
			return fmt.Errorf("自動停止授權已解除")
		}
		if err := a.stopGuard(target, pkg); err != nil {
			return err
		}
		current, s, currentRuntime := a.ruleSnapshot(target.Serial)
		if currentRuntime != rt || current.Identity != target.Identity {
			return fmt.Errorf("規則工作階段已變更")
		}
		// A newer failed/changed sample must invalidate the previously chosen
		// candidate, even if that older sample is still within its age limit.
		var latest *device.AppReading
		for i := range current.Apps {
			if current.Apps[i].Package == pkg {
				latest = &current.Apps[i]
				break
			}
		}
		if latest == nil || latest.Started.Before(candidate.Started) {
			return fmt.Errorf("候選採樣已移除或時間倒退")
		}
		e, _ := ruleEvidence(current, *latest, s, nil, true, selectedLow, time.Now())
		if !e.Valid || !e.Allowed || e.Protected {
			return fmt.Errorf("採樣過期、允許清單或保護狀態已變更")
		}
		if selectedLow {
			if e.Total <= 0 || e.Available < 0 || float64(e.Available)/float64(e.Total) >= automation.FromSafety(s.Safety).Low {
				return fmt.Errorf("低 RAM 條件已解除")
			}
		} else if e.Threshold <= 0 || e.PSS <= e.Threshold {
			return fmt.Errorf("App 門檻條件已解除")
		}
		return nil
	}
	if err = guard(ctx); err == nil {
		var p device.Package
		p, _, err = target.StopSafety(ctx, pkg)
		if err == nil {
			err = a.executor.Run(ctx, automation.Stop{Android: target, Package: pkg, Install: p.Install, Confirmed: true, Automatic: true, Reason: fmt.Sprintf("自動規則；低 RAM=%t；PSS=%d；樣本起始=%s", selectedLow, *candidate.PSS, candidate.Started.UTC().Format(time.RFC3339Nano)), Guard: guard, BeforeSend: func(c context.Context, exclude int64) error {
				attempts, e := a.recentAttempts(c, target, exclude)
				if e != nil {
					return e
				}
				return automation.Limit(attempts, automation.FromSafety(settings.Safety), pkg, time.Now())
			}})
		}
	}
	rt.mu.Lock()
	if err != nil {
		rt.reset("observe")
		mode, reason = "observe", "本輪停止已阻擋或結果不明，已解除啟用："+err.Error()
	} else {
		rt.engine.Record(pkg, time.Now())
		reason = "已執行一筆停止，等待新採樣；不以 RAM 差值宣稱釋放量"
	}
	rt.mu.Unlock()
	a.ruleStatus(target, mode, reason)
	a.publish()
}
