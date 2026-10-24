package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const schema = 7

type Store struct {
	db         *sql.DB
	reader     *sql.DB
	mu         sync.Mutex
	path       string
	writes     chan writeRequest
	writerDone chan struct{}
	closed     bool
	closeOnce  sync.Once
	closeErr   error
}
type Sample struct {
	Device             string
	User               int
	Session, Package   string
	Started, Completed time.Time
	Total, Value       *int64
	Status             string
}
type Event struct {
	ID                                             int64
	At                                             time.Time
	Device, Session, Package, Kind, Result, Detail string
	User                                           int
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		return nil, e
	}
	db.SetMaxOpenConns(1)
	fail := func(e error) (*Store, error) { db.Close(); return nil, e }
	var version int
	if e = db.QueryRow("PRAGMA user_version").Scan(&version); e != nil {
		return fail(e)
	}
	if version > schema {
		return fail(fmt.Errorf("資料庫結構較新，拒絕寫入"))
	}
	for _, q := range []string{"PRAGMA journal_mode=WAL", "PRAGMA foreign_keys=ON", "PRAGMA busy_timeout=3000", "PRAGMA synchronous=FULL"} {
		if _, e = db.Exec(q); e != nil {
			return fail(e)
		}
	}
	if version == 0 {
		tx, e := db.Begin()
		if e != nil {
			return fail(e)
		}
		defer tx.Rollback()
		_, e = tx.Exec(`
CREATE TABLE samples(id INTEGER PRIMARY KEY, device TEXT NOT NULL, user_id INTEGER NOT NULL, session TEXT NOT NULL, package TEXT NOT NULL, started INTEGER NOT NULL, completed INTEGER NOT NULL, total INTEGER, value INTEGER, status TEXT NOT NULL);
CREATE INDEX samples_scope ON samples(device,user_id,package,started);
CREATE TABLE events(id INTEGER PRIMARY KEY, at INTEGER NOT NULL, device TEXT NOT NULL, user_id INTEGER NOT NULL, session TEXT NOT NULL, package TEXT NOT NULL, kind TEXT NOT NULL, result TEXT NOT NULL, detail TEXT NOT NULL);
CREATE INDEX events_scope ON events(device,at);
CREATE TABLE records(kind TEXT NOT NULL, key TEXT NOT NULL, payload BLOB NOT NULL, PRIMARY KEY(kind,key));
PRAGMA user_version=1;`)
		if e != nil {
			return fail(e)
		}
		if e = tx.Commit(); e != nil {
			return fail(e)
		}
	}
	if e = migrate(db, path, version == 0, diskFree); e != nil {
		return fail(e)
	}
	reader, e := openReader(path)
	if e != nil {
		return fail(e)
	}
	s := &Store{db: db, reader: reader, path: path, writes: make(chan writeRequest, writerCapacity), writerDone: make(chan struct{})}
	go s.writer()
	return s, nil
}
func (s *Store) Sample(ctx context.Context, v Sample) error {
	return s.Samples(ctx, []Sample{v})
}
func (s *Store) History(ctx context.Context, device string, user int, pkg string, from, to time.Time, limit int) ([]Sample, error) {
	if limit < 1 || limit > 10000 {
		return nil, fmt.Errorf("查詢筆數須為 1 至 10000")
	}
	rows, e := s.reader.QueryContext(ctx, `SELECT session,started,completed,total,value,status FROM samples WHERE device=? AND user_id=? AND package=? AND started>=? AND started<=? ORDER BY started DESC LIMIT ?`, device, user, pkg, from.UnixMilli(), to.UnixMilli(), limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []Sample
	for rows.Next() {
		v := Sample{Device: device, User: user, Package: pkg}
		var a, b int64
		if e = rows.Scan(&v.Session, &a, &b, &v.Total, &v.Value, &v.Status); e != nil {
			return nil, e
		}
		v.Started = time.UnixMilli(a)
		v.Completed = time.UnixMilli(b)
		out = append(out, v)
	}
	return out, rows.Err()
}

// Audit returns only after the FULL synchronous transaction has committed.
func (s *Store) Audit(ctx context.Context, v Event) (int64, error) {
	if v.At.IsZero() {
		v.At = time.Now()
	}
	var id int64
	e := s.write(ctx, func() error {
		r, err := s.db.ExecContext(ctx, `INSERT INTO events(at,device,user_id,session,package,kind,result,detail) VALUES(?,?,?,?,?,?,?,?)`, v.At.UnixMilli(), v.Device, v.User, v.Session, v.Package, v.Kind, v.Result, v.Detail)
		if err != nil {
			return err
		}
		id, err = r.LastInsertId()
		return err
	})
	return id, e
}
func (s *Store) Finish(ctx context.Context, id int64, result, detail string) error {
	return s.write(ctx, func() error {
		// Cooldown starts no earlier than completion/unknown classification, not the
		// initial prepared record before potentially slow safety checks.
		r, e := s.db.ExecContext(ctx, `UPDATE events SET result=?,detail=?,at=CASE WHEN kind='force-stop' THEN ? ELSE at END WHERE id=? AND result='prepared'`, result, detail, time.Now().UnixMilli(), id)
		if e != nil {
			return e
		}
		n, e := r.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 {
			return fmt.Errorf("稽核事件不存在或已結案")
		}
		return nil
	})
}
func (s *Store) Events(ctx context.Context, device string, limit int) ([]Event, error) {
	if limit < 1 || limit > 1000 {
		return nil, fmt.Errorf("事件上限無效")
	}
	rows, e := s.reader.QueryContext(ctx, `SELECT id,at,device,user_id,session,package,kind,result,detail FROM events WHERE (?='' OR device=?) ORDER BY id DESC LIMIT ?`, device, device, limit)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var v Event
		var at int64
		if e = rows.Scan(&v.ID, &at, &v.Device, &v.User, &v.Session, &v.Package, &v.Kind, &v.Result, &v.Detail); e != nil {
			return nil, e
		}
		v.At = time.UnixMilli(at)
		out = append(out, v)
	}
	return out, rows.Err()
}
func (s *Store) Put(ctx context.Context, kind, key string, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return s.write(ctx, func() error {
		_, err := s.db.ExecContext(ctx, `INSERT INTO records(kind,key,payload) VALUES(?,?,?) ON CONFLICT(kind,key) DO UPDATE SET payload=excluded.payload`, kind, key, b)
		return err
	})
}
func (s *Store) Get(ctx context.Context, kind, key string, v any) error {
	var b []byte
	if e := s.reader.QueryRowContext(ctx, "SELECT payload FROM records WHERE kind=? AND key=?", kind, key).Scan(&b); e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}

type Record struct {
	Kind, Key string
	Value     any
}

// PutRecords commits related state and its immutable-identity history together.
func (s *Store) PutRecords(ctx context.Context, records []Record) error {
	if len(records) == 0 || len(records) > 100 {
		return fmt.Errorf("紀錄批次大小無效")
	}
	encoded := make([][]byte, len(records))
	for i, r := range records {
		b, err := json.Marshal(r.Value)
		if err != nil {
			return err
		}
		encoded[i] = b
	}
	return s.write(ctx, func() error {
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for i, r := range records {
			if _, err = tx.ExecContext(ctx, `INSERT INTO records(kind,key,payload) VALUES(?,?,?) ON CONFLICT(kind,key) DO UPDATE SET payload=excluded.payload`, r.Kind, r.Key, encoded[i]); err != nil {
				return err
			}
		}
		return tx.Commit()
	})
}

func (s *Store) ListRecords(ctx context.Context, kind string, limit int) (map[string]json.RawMessage, error) {
	if limit < 1 || limit > 10000 {
		return nil, fmt.Errorf("紀錄筆數上限無效")
	}
	rows, err := s.reader.QueryContext(ctx, `SELECT key,payload FROM records WHERE kind=? ORDER BY key LIMIT ?`, kind, limit+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]json.RawMessage{}
	for rows.Next() {
		var key string
		var b []byte
		if err = rows.Scan(&key, &b); err != nil {
			return nil, err
		}
		if len(out) == limit {
			return nil, fmt.Errorf("%w：紀錄數超出安全讀取上限", ErrLimit)
		}
		out[key] = json.RawMessage(b)
	}
	return out, rows.Err()
}
func (s *Store) Bytes() int64 {
	var n int64
	for _, p := range []string{s.path, s.path + "-wal", s.path + "-shm"} {
		if f, e := os.Stat(p); e == nil {
			n += f.Size()
		}
	}
	return n
}

// Audit, catalog and recovery records are never capacity victims.
func (s *Store) Cleanup(ctx context.Context, days int, quota int64) error {
	if days < 1 || quota < 16<<20 {
		return fmt.Errorf("保留設定無效")
	}
	return s.write(ctx, func() error {
		if _, e := s.db.ExecContext(ctx, `DELETE FROM launch_events WHERE id IN (SELECT id FROM launch_events WHERE at<? ORDER BY at LIMIT 2000)`, time.Now().Add(-time.Duration(days)*24*time.Hour).UnixMilli()); e != nil {
			return e
		}
		_, e := s.db.ExecContext(ctx, `DELETE FROM samples WHERE id IN (SELECT id FROM samples WHERE started<? ORDER BY started LIMIT 2000)`, time.Now().Add(-time.Duration(days)*24*time.Hour).UnixMilli())
		if e != nil {
			return e
		}
		if s.Bytes() > quota {
			if _, e = s.db.ExecContext(ctx, `DELETE FROM launch_events WHERE id IN (SELECT id FROM launch_events ORDER BY at LIMIT 2000)`); e != nil {
				return e
			}
			_, e = s.db.ExecContext(ctx, `DELETE FROM samples WHERE id IN (SELECT id FROM samples ORDER BY started LIMIT 2000)`)
		}
		if e != nil {
			return e
		}
		_, e = s.db.ExecContext(ctx, "PRAGMA wal_checkpoint(PASSIVE)")
		return e
	})
}
