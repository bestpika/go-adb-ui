package store

import (
	"context"
	"encoding/json"
	"fmt"
)

// NameRecords reads only name metadata, never the cached image bytes.
func (s *Store) NameRecords(ctx context.Context) ([]json.RawMessage, error) {
	rows, e := s.reader.QueryContext(ctx, `SELECT json_object('Package',json_extract(payload,'$.Package'),'Local',json_extract(payload,'$.Local'),'Play',json_extract(payload,'$.Play'),'Labels',json_extract(payload,'$.Labels')) FROM records WHERE kind='app_name' LIMIT 10001`)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []json.RawMessage
	size := 0
	for rows.Next() {
		var b []byte
		if e = rows.Scan(&b); e != nil {
			return nil, e
		}
		size += len(b)
		if len(out) >= 10000 || size > 8<<20 {
			return nil, fmt.Errorf("%w：名稱快取匯入超過上限", ErrLimit)
		}
		out = append(out, json.RawMessage(b))
	}
	return out, rows.Err()
}
