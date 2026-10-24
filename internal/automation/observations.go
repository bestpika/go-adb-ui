package automation

import (
	"sort"
	"time"
)

// Observation summaries are diagnostic only, never stop attempts or rule evidence.
type Observation struct {
	Package, Rule, Reason string
	Count                 uint64
	First, Last           time.Time
}

type ObservationSummary struct {
	From, To time.Time
	Entries  []Observation
	Overflow uint64
}

// Observations is owned by the connection runtime's mutex.
type Observations struct {
	from, to time.Time
	entries  map[[3]string]Observation
	overflow uint64
}

func (o *Observations) Add(now time.Time, pkg, rule, reason string) {
	if o.entries == nil {
		o.entries = make(map[[3]string]Observation)
		o.from = now
	}
	o.to = now
	key := [3]string{pkg, rule, reason}
	v, exists := o.entries[key]
	if !exists && len(o.entries) >= 128 {
		o.overflow++
		return
	}
	if !exists {
		v = Observation{Package: pkg, Rule: rule, Reason: reason, First: now}
	}
	v.Last, v.Count = now, v.Count+1
	o.entries[key] = v
}

func (o *Observations) Take(now time.Time, force bool) *ObservationSummary {
	if len(o.entries) == 0 || (!force && !now.Before(o.from) && now.Sub(o.from) < time.Minute) {
		return nil
	}
	s := &ObservationSummary{From: o.from, To: o.to, Overflow: o.overflow}
	for _, v := range o.entries {
		s.Entries = append(s.Entries, v)
	}
	sort.Slice(s.Entries, func(i, j int) bool {
		a, b := s.Entries[i], s.Entries[j]
		if a.Package != b.Package {
			return a.Package < b.Package
		}
		if a.Rule != b.Rule {
			return a.Rule < b.Rule
		}
		return a.Reason < b.Reason
	})
	*o = Observations{}
	return s
}
