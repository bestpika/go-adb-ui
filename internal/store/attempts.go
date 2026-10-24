package store

import (
	"context"
	"fmt"
	"time"
)

// RecentStops includes prepared/unknown attempts across sessions, not only successes.
// Future timestamps are deliberately returned so callers can reject clock rollback.
func (s *Store) RecentStops(ctx context.Context, device string, user int, since time.Time, exclude int64) ([]Event, error) {
	rows, err := s.reader.QueryContext(ctx, `SELECT id,at,package,result FROM events WHERE device=? AND user_id=? AND kind='force-stop' AND result!='aborted' AND (at>=? OR result='prepared') AND id!=? ORDER BY at LIMIT 10001`, device, user, since.UnixMilli(), exclude)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		if len(out) == 10000 {
			return nil, fmt.Errorf("%w：近期停止稽核超出安全上限", ErrLimit)
		}
		v := Event{Device: device, User: user}
		var at int64
		if err = rows.Scan(&v.ID, &at, &v.Package, &v.Result); err != nil {
			return nil, err
		}
		v.At = time.UnixMilli(at)
		out = append(out, v)
	}
	return out, rows.Err()
}
