package store

import (
	"context"
	"fmt"
	"time"
)

// Bucket preserves extrema of every valid sample. Mixed/unknown intervals are
// explicitly marked rather than interpolated. This is display data, never rule evidence.
type Bucket struct {
	Index, Count, Missing int
	Min, Max, First, Last int64
	Session               string
	Break                 bool
}
type Series struct {
	Package          string
	Samples, Missing int
	Buckets          []Bucket
}
type Comparison struct {
	Device      string
	User        int
	From, To    time.Time
	Width       int
	Series      []Series
	Markers     []ChartMarker
	MarkerError string
}

// ChartMarker is display-only context, never automation evidence.
type ChartMarker struct {
	ID, Source, Package, Kind, Detail string
	At                                time.Time
}

// Compare streams the whole requested interval, with bounded result memory.
// It fails explicitly on resource limits instead of silently showing only the newest rows.
func (s *Store) Compare(ctx context.Context, device string, user int, packages []string, from, to time.Time, width int, period time.Duration) (*Comparison, error) {
	if device == "" || user < 0 || period < time.Second || len(packages) < 1 || len(packages) > 8 || width < 1 || width > 1200 || !to.After(from) || to.Sub(from) > 30*24*time.Hour {
		return nil, fmt.Errorf("歷史範圍須在 30 天內，最多比較 8 組")
	}
	out := &Comparison{Device: device, User: user, From: from, To: to, Width: width}
	seen := map[string]bool{}
	span := to.Sub(from).Milliseconds()
	if span < int64(width) {
		return nil, fmt.Errorf("歷史範圍過短")
	}
	scanned := 0
	for _, pkg := range packages {
		if seen[pkg] {
			return nil, fmt.Errorf("比較套件重複")
		}
		seen[pkg] = true
		series := Series{Package: pkg}
		var previous int64
		rows, err := s.reader.QueryContext(ctx, `SELECT session,started,value,status FROM samples WHERE device=? AND user_id=? AND package=? AND started>=? AND started<=? ORDER BY started,id`, device, user, pkg, from.UnixMilli(), to.UnixMilli())
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var session, status string
			var started int64
			var value *int64
			if err = rows.Scan(&session, &started, &value, &status); err != nil {
				break
			}
			scanned++
			if scanned > 1000000 {
				err = fmt.Errorf("%w：歷史資料超過一百萬筆，請縮短範圍", ErrLimit)
				break
			}
			index := int((started - from.UnixMilli()) * int64(width) / span)
			if index >= width {
				index = width - 1
			}
			if len(series.Buckets) == 0 || series.Buckets[len(series.Buckets)-1].Index != index {
				series.Buckets = append(series.Buckets, Bucket{Index: index, Session: session})
			}
			b := &series.Buckets[len(series.Buckets)-1]
			series.Samples++
			if b.Session != session || session == "" || (series.Samples > 1 && started-previous > 2*period.Milliseconds()) {
				b.Break = true
			}
			previous = started
			if status != "valid" || value == nil || *value < 0 {
				b.Missing++
				series.Missing++
				b.Break = true
				continue
			}
			if b.Count == 0 {
				b.Min, b.Max, b.First = *value, *value, *value
			}
			b.Count++
			b.Last = *value
			if *value < b.Min {
				b.Min = *value
			}
			if *value > b.Max {
				b.Max = *value
			}
		}
		if err == nil {
			err = rows.Err()
		}
		rows.Close()
		if err != nil {
			return nil, err
		}
		out.Series = append(out.Series, series)
	}
	return out, nil
}
