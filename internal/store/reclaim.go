package store

import (
	"context"
	"errors"
	"fmt"
)

var ErrMaintenanceUnavailable = errors.New("目前無法安全整理資料庫")

// Reclaim rewrites live pages only. It never selects records for deletion.
// Caller cancellation interrupts SQLite; VACUUM is transactional.
func (s *Store) Reclaim(ctx context.Context) (int64, int64, error) {
	return s.reclaim(ctx, diskFree)
}

func (s *Store) reclaim(ctx context.Context, space func(string) (uint64, error)) (before, after int64, err error) {
	err = s.write(ctx, func() error {
		before = s.Bytes()
		free, e := space(s.path)
		if e != nil {
			return fmt.Errorf("%w：無法檢查可用空間", ErrMaintenanceUnavailable)
		}
		if free < uint64(before)*2+(16<<20) {
			return fmt.Errorf("%w：至少需要目前資料量兩倍加 16 MiB 的餘裕", ErrMaintenanceUnavailable)
		}
		var busy, log, checkpointed int
		if e = s.db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &log, &checkpointed); e != nil {
			return e
		}
		if busy != 0 {
			return fmt.Errorf("%w：仍有查詢使用 WAL", ErrMaintenanceUnavailable)
		}
		if _, e = s.db.ExecContext(ctx, "VACUUM"); e != nil {
			return e
		}
		if e = s.db.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &log, &checkpointed); e != nil {
			return e
		}
		after = s.Bytes()
		return nil
	})
	return
}
