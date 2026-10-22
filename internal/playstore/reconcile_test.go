package playstore

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

type durableRecords struct {
	rows map[string]json.RawMessage
	fail bool
}

func (r *durableRecords) Put(_ context.Context, _, key string, v any) error {
	if r.fail {
		return os.ErrPermission
	}
	b, e := json.Marshal(v)
	if e == nil {
		r.rows[key] = b
	}
	return e
}
func (r *durableRecords) ListRecords(context.Context, string, int) (map[string]json.RawMessage, error) {
	if r.fail {
		return nil, os.ErrPermission
	}
	return r.rows, nil
}
func fixtureOperation() Operation {
	return Operation{Format: 1, ID: NewID(), Device: "fake", Session: "connection", Install: "install", Game: "org.game", Status: "disabled", Original: 0, At: time.Now().UTC()}
}
func TestReconcileCrashBoundaries(t *testing.T) {
	for _, mode := range []string{"db-only", "file-only", "different-progress", "same"} {
		t.Run(mode, func(t *testing.T) {
			r := &durableRecords{rows: map[string]json.RawMessage{}}
			s := &Service{Directory: t.TempDir(), Records: r}
			v := fixtureOperation()
			if mode != "file-only" {
				if err := r.Put(context.Background(), "store-operation", v.ID, v); err != nil {
					t.Fatal(err)
				}
			}
			if mode != "db-only" {
				f := v
				if mode == "different-progress" {
					f.Status = "restored"
				}
				if err := s.file(f); err != nil {
					t.Fatal(err)
				}
			}
			rows, err := s.Reconcile(context.Background())
			if err != nil || len(rows) != 1 {
				t.Fatal(rows, err)
			}
			if mode == "different-progress" && rows[0].Status != "unknown" {
				t.Fatal("進度差異誤認完成")
			}
			files, err := s.Load()
			if err != nil || len(files) != 1 || files[0].Status != rows[0].Status {
				t.Fatal(files, err)
			}
			var db Operation
			if err = json.Unmarshal(r.rows[v.ID], &db); err != nil || db.Status != rows[0].Status {
				t.Fatal(db, err)
			}
		})
	}
}
func TestEvidenceConflictPreserved(t *testing.T) {
	r := &durableRecords{rows: map[string]json.RawMessage{}}
	s := &Service{Directory: t.TempDir(), Records: r}
	v := fixtureOperation()
	if err := r.Put(context.Background(), "store-operation", v.ID, v); err != nil {
		t.Fatal(err)
	}
	f := v
	f.Original = 1
	if err := s.file(f); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Reconcile(context.Background()); err == nil {
		t.Fatal("接受原始值衝突")
	}
	files, err := s.Load()
	if err != nil || files[0].Original != 1 {
		t.Fatal("覆寫衝突證據", err)
	}
}
func TestIndependentRestoreWithoutDatabase(t *testing.T) {
	s := &Service{Directory: t.TempDir()}
	v := fixtureOperation()
	if err := s.file(v); err != nil {
		t.Fatal(err)
	}
	b := &backend{state: State{Device: v.Device, Session: "new", Install: v.Install, Enabled: 3, Installed: true, ForegroundKnown: true, DefaultSupported: true}}
	got, err := s.Restore(context.Background(), b, v, true)
	if err != nil || got.Status != "restored" || len(b.sent) != 1 || b.sent[0] != 0 {
		t.Fatal(got, b.sent, err)
	}
}
func TestRestoreDoesNotOverwriteExternalState(t *testing.T) {
	for _, state := range []int{1, 2, 4} {
		s := &Service{Directory: t.TempDir()}
		v := fixtureOperation()
		b := &backend{state: State{Device: v.Device, Session: "new", Install: v.Install, Enabled: state, Installed: true, ForegroundKnown: true, DefaultSupported: true}}
		if _, err := s.Restore(context.Background(), b, v, true); err == nil || len(b.sent) != 0 {
			t.Fatal(state, err, b.sent)
		}
	}
}
