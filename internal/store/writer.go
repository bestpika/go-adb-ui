package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
)

var ErrQueueFull = errors.New("資料寫入佇列已滿，本次未接受寫入")
var ErrClosed = errors.New("資料庫已關閉")

const writerCapacity = 128

type writeRequest struct {
	ctx  context.Context
	run  func() error
	done chan error
}

// Once accepted, a caller waits for the transaction outcome, not merely enqueue.
// Cancellation is checked again by the writer and by each SQL operation.
func (s *Store) write(ctx context.Context, run func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r := writeRequest{ctx: ctx, run: run, done: make(chan error, 1)}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return ErrClosed
	}
	select {
	case s.writes <- r:
		s.mu.Unlock()
	default:
		s.mu.Unlock()
		return ErrQueueFull
	}
	return <-r.done
}

func (s *Store) writer() {
	defer close(s.writerDone)
	for r := range s.writes {
		err := r.ctx.Err()
		if err == nil {
			err = r.run()
		}
		r.done <- err
	}
}

func openReader(path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	q := url.Values{"mode": {"ro"}, "_pragma": {"query_only(1)", "busy_timeout(3000)"}}
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(2)
	if err = db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("開啟唯讀連線：%w", err)
	}
	return db, nil
}

func (s *Store) Close() error {
	s.mu.Lock()
	if !s.closed {
		s.closed = true
		close(s.writes)
	}
	s.mu.Unlock()
	<-s.writerDone
	s.closeOnce.Do(func() { s.closeErr = errors.Join(s.reader.Close(), s.db.Close()) })
	return s.closeErr
}

// Samples commits a bounded batch atomically. Pointer values are copied before
// queuing so a caller cannot change values while a request waits its turn.
func (s *Store) Samples(ctx context.Context, samples []Sample) error {
	if len(samples) < 1 || len(samples) > 100 {
		return fmt.Errorf("樣本批次須為 1 至 100 筆")
	}
	batch := append([]Sample(nil), samples...)
	for i := range batch {
		if p := batch[i].Value; p != nil {
			n := *p
			batch[i].Value = &n
		}
		if p := batch[i].Total; p != nil {
			n := *p
			batch[i].Total = &n
		}
	}
	return s.write(ctx, func() error {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, v := range batch {
			_, err = tx.ExecContext(ctx, `INSERT INTO samples(device,user_id,session,package,started,completed,total,value,status) VALUES(?,?,?,?,?,?,?,?,?)`, v.Device, v.User, v.Session, v.Package, v.Started.UTC().UnixMilli(), v.Completed.UTC().UnixMilli(), v.Total, v.Value, v.Status)
			if err != nil {
				return err
			}
		}
		return tx.Commit()
	})
}
