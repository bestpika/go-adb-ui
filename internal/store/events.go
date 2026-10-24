package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// EventFilter uses a fixed time window and an ID cursor, never SQL fragments.
type EventFilter struct {
	Device                string
	User                  *int
	Package, Kind, Result string
	From, To              time.Time
	BeforeID              int64
	Limit                 int
}

type EventPage struct {
	Filter EventFilter
	Events []Event
	NextID int64
}

func (s *Store) QueryEvents(ctx context.Context, f EventFilter) (*EventPage, error) {
	if f.Limit < 1 || f.Limit > 1000 || f.BeforeID < 0 || f.From.IsZero() || !f.To.After(f.From) || f.To.Sub(f.From) > 30*24*time.Hour || len(f.Device) > 256 || (f.User != nil && (*f.User < 0 || f.Device == "")) {
		return nil, fmt.Errorf("稽核篩選範圍無效")
	}
	for _, text := range []string{f.Device, f.Package, f.Kind, f.Result} {
		if len(text) > 256 || strings.ContainsAny(text, "\x00\r\n") {
			return nil, fmt.Errorf("稽核篩選文字無效")
		}
	}
	user := -1
	if f.User != nil {
		user = *f.User
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT id,at,device,user_id,session,package,kind,result,detail FROM events
WHERE at>=? AND at<=? AND (?='' OR device=?) AND (?<0 OR user_id=?)
AND (?='' OR package=?) AND (?='' OR kind=?) AND (?='' OR result=?)
AND (?=0 OR id<?) ORDER BY id DESC LIMIT ?`, f.From.UnixMilli(), f.To.UnixMilli(), f.Device, f.Device, user, user, f.Package, f.Package, f.Kind, f.Kind, f.Result, f.Result, f.BeforeID, f.BeforeID, f.Limit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	page := &EventPage{Filter: f}
	if f.User != nil {
		u := *f.User
		page.Filter.User = &u
	}
	for rows.Next() {
		var v Event
		var at int64
		if err := rows.Scan(&v.ID, &at, &v.Device, &v.User, &v.Session, &v.Package, &v.Kind, &v.Result, &v.Detail); err != nil {
			return nil, err
		}
		if len(page.Events) == f.Limit {
			page.NextID = page.Events[len(page.Events)-1].ID
			break
		}
		v.At = time.UnixMilli(at)
		page.Events = append(page.Events, v)
	}
	return page, rows.Err()
}
