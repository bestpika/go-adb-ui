package store

import (
	"context"
	"encoding/json"
	"fmt"
)

// Only the retired APK cache is removed; aliases and durable evidence are untouched.
func (s *Store) DeleteLegacyNameCache(ctx context.Context) error {
	return s.write(ctx, func() error { _, err := s.db.ExecContext(ctx, `DELETE FROM records WHERE kind='app_name'`); return err })
}

func (s *Store) ImportedNames(ctx context.Context, limit int, out any) error {
	var raw []byte
	var size int
	if err := s.reader.QueryRowContext(ctx, `SELECT length(payload) FROM records WHERE kind='name-import' AND key='all'`).Scan(&size); err != nil {
		return err
	}
	if size > limit {
		return fmt.Errorf("匯入紀錄過大")
	}
	if err := s.reader.QueryRowContext(ctx, `SELECT payload FROM records WHERE kind='name-import' AND key='all' AND length(payload)<=?`, limit).Scan(&raw); err != nil {
		return err
	}
	if len(raw) > limit {
		return fmt.Errorf("匯入紀錄過大")
	}
	return json.Unmarshal(raw, out)
}
