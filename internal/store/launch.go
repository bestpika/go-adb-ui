package store

import (
	"context"
	"encoding/json"
	"fmt"
)

type LaunchRecord struct {
	ID                 int64
	Device             string
	User               int
	At                 int64
	Track, Fingerprint string
	Payload            json.RawMessage
}

func (s *Store) SaveLaunches(ctx context.Context, items []LaunchRecord) error {
	if len(items) > 1000 {
		return fmt.Errorf("外部紀錄批次過大")
	}
	if len(items) == 0 {
		return nil
	}
	return s.write(ctx, func() error {
		tx, e := s.db.BeginTx(ctx, nil)
		if e != nil {
			return e
		}
		defer tx.Rollback()
		for _, v := range items {
			if v.Device == "" || v.User < 0 || v.Track == "" || v.Fingerprint == "" || len(v.Payload) > 65536 || !json.Valid(v.Payload) {
				return fmt.Errorf("外部紀錄無效")
			}
			if _, e = tx.ExecContext(ctx, `INSERT OR IGNORE INTO launch_events(device,user_id,at,track,fingerprint,payload) VALUES(?,?,?,?,?,?)`, v.Device, v.User, v.At, v.Track, v.Fingerprint, []byte(v.Payload)); e != nil {
				return e
			}
		}
		return tx.Commit()
	})
}
func (s *Store) Launches(ctx context.Context, device string, user int, before int64, limit int) ([]LaunchRecord, error) {
	if limit < 1 || limit > 1000 {
		return nil, fmt.Errorf("外部紀錄查詢上限無效")
	}
	rows, e := s.reader.QueryContext(ctx, `SELECT id,at,track,fingerprint,payload FROM launch_events WHERE device=? AND user_id=? AND (?=0 OR id<?) ORDER BY id DESC LIMIT ?`, device, user, before, before, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []LaunchRecord
	for rows.Next() {
		v := LaunchRecord{Device: device, User: user}
		if e = rows.Scan(&v.ID, &v.At, &v.Track, &v.Fingerprint, &v.Payload); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
