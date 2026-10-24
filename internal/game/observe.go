package game

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// Observations are evidence, not a diagnosis of why Android changed processes.
type Observation struct {
	At                                 time.Time
	ForegroundChecked, ForegroundKnown bool
	Foreground                         []string
	ProcessesChecked, ProcessesKnown   bool
	Processes                          []string
}

func (s *Service) Observe(ctx context.Context, device string, user int, connection string, o Observation) error {
	if o.At.IsZero() || len(o.Foreground) > 64 || len(o.Processes) > 64 {
		return fmt.Errorf("遊戲觀察超出限制")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	k := Key(device, user)
	v := clone(s.states[k])
	c := v.Current
	if c == nil || c.Status != "active" || c.Connection != connection || o.At.Before(c.Started) {
		return nil
	}
	changed := false
	mark := func(kind, detail string) {
		if len(c.Markers) < 10000 {
			c.Markers = append(c.Markers, Marker{At: o.At, Kind: kind, Detail: detail})
		}
		changed = true
	}
	if o.ForegroundChecked && o.At.After(c.ForegroundAt) {
		o.Foreground = append([]string(nil), o.Foreground...)
		sort.Strings(o.Foreground)
		if c.ForegroundAt.IsZero() || c.ForegroundKnown != o.ForegroundKnown || !slices.Equal(c.Foreground, o.Foreground) {
			detail := "前景未知；輪詢不能保證抓到所有廣告或跳轉"
			if o.ForegroundKnown {
				detail = "觀察到前景：" + strings.Join(o.Foreground, "、") + "；不代表廣告或重啟原因"
			}
			kind := "foreground"
			if o.ForegroundKnown && slices.Contains(o.Foreground, "com.android.vending") {
				kind = "store-transition"
			}
			mark(kind, detail)
		}
		c.ForegroundAt, c.ForegroundKnown = o.At, o.ForegroundKnown
		c.Foreground = append([]string(nil), o.Foreground...)
		changed = true
	}
	if o.ProcessesChecked && o.At.After(c.ProcessesAt) {
		o.Processes = append([]string(nil), o.Processes...)
		sort.Strings(o.Processes)
		if c.ProcessesAt.IsZero() || c.ProcessesKnown != o.ProcessesKnown || !slices.Equal(c.Processes, o.Processes) {
			detail := "程序歸屬或開始時間未知；不推定遊戲已被回收"
			if o.ProcessesKnown {
				detail = "程序生命週期線索：" + strings.Join(o.Processes, "、") + "；集合改變可能只是子程序，不能單憑此判定遊戲重啟或低記憶體"
				if len(o.Processes) == 0 {
					detail = "可靠查詢未見遊戲程序；原因未知，不以 0 代替 PSS"
				}
			}
			mark("process-change", detail)
		}
		c.ProcessesAt, c.ProcessesKnown = o.At, o.ProcessesKnown
		c.Processes = append([]string(nil), o.Processes...)
		changed = true
	}
	if !changed {
		return nil
	}
	if err := s.persistState(ctx, v, true); err != nil {
		return err
	}
	s.states[k] = v
	return nil
}
