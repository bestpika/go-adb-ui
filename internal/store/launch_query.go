package store

import (
	"context"
	"fmt"
	"strings"
)

type LaunchScope struct {
	Device string
	User   int
}
type LaunchQuery struct {
	AllScopes        bool
	Device           string
	User             int
	Before, From, To int64
	Limit            int
	Text             string
	Packages         []string
}

func (s *Store) LaunchScopes(ctx context.Context) ([]LaunchScope, error) {
	rows, e := s.reader.QueryContext(ctx, `SELECT DISTINCT device,user_id FROM launch_events ORDER BY device,user_id LIMIT 1001`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []LaunchScope
	for rows.Next() {
		var v LaunchScope
		if e = rows.Scan(&v.Device, &v.User); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	if len(out) > 1000 {
		return nil, ErrLimit
	}
	return out, rows.Err()
}
func (s *Store) QueryLaunches(ctx context.Context, q LaunchQuery) ([]LaunchRecord, error) {
	if !q.AllScopes && q.Device == "" || q.User < 0 || q.Limit < 1 || q.Limit > 1000 || len(q.Text) > 512 || len(q.Packages) > 10000 || q.From < 0 || q.To < q.From {
		return nil, fmt.Errorf("外部紀錄查詢條件無效")
	}
	query := `SELECT id,device,user_id,at,track,fingerprint,payload FROM launch_events WHERE (? OR (device=? AND user_id=?)) AND (?=0 OR id<?) AND at>=? AND at<=? AND instr(lower(coalesce(json_extract(payload,'$.SourcePackage'),'')||' '||coalesce(json_extract(payload,'$.Candidates'),'')||' '||coalesce(json_extract(payload,'$.TargetPackage'),'')||' '||coalesce(json_extract(payload,'$.Component'),'')||' '||coalesce(json_extract(payload,'$.URI'),'')),lower(?))>0`
	args := []any{q.AllScopes, q.Device, q.User, q.Before, q.Before, q.From, q.To, q.Text}
	if len(q.Packages) > 0 {
		marks := strings.TrimSuffix(strings.Repeat("?,", len(q.Packages)), ",")
		query += ` AND (json_extract(payload,'$.SourcePackage') IN (` + marks + `) OR EXISTS(SELECT 1 FROM json_each(payload,'$.Candidates') WHERE value IN (` + marks + `)))`
		for i := 0; i < 2; i++ {
			for _, p := range q.Packages {
				args = append(args, p)
			}
		}
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, q.Limit)
	rows, e := s.reader.QueryContext(ctx, query, args...)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []LaunchRecord
	for rows.Next() {
		var v LaunchRecord
		if e = rows.Scan(&v.ID, &v.Device, &v.User, &v.At, &v.Track, &v.Fingerprint, &v.Payload); e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
