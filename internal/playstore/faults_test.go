package playstore

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Faults only touch files owned by the individual test; no device is involved.
type faultRecords struct {
	durableRecords
	put func(Operation) error
}

func (r *faultRecords) Put(ctx context.Context, kind, key string, value any) error {
	v := value.(Operation)
	if r.put != nil {
		if err := r.put(v); err != nil {
			return err
		}
	}
	return r.durableRecords.Put(ctx, kind, key, value)
}

type faultBackend struct {
	backend
	checks  int
	inspect func(int, *State) error
	set     func(context.Context, int) error
}

func (b *faultBackend) Set(ctx context.Context, value int) error {
	if b.set != nil {
		b.sent = append(b.sent, value)
		return b.set(ctx, value)
	}
	return b.backend.Set(ctx, value)
}

func (b *faultBackend) Inspect(context.Context) (State, error) {
	b.checks++
	if b.inspect != nil {
		if err := b.inspect(b.checks, &b.state); err != nil {
			return State{}, err
		}
	}
	return b.state, nil
}

func faultFixture(t *testing.T, original int) (*Service, *faultRecords, *faultBackend) {
	t.Helper()
	r := &faultRecords{durableRecords: durableRecords{rows: map[string]json.RawMessage{}}}
	s := &Service{Directory: t.TempDir(), Records: r}
	b := &faultBackend{backend: backend{state: State{Device: "fake", Session: "connection", Install: "install", Enabled: original, Installed: true, Usable: true, ForegroundKnown: true, DefaultSupported: true}}}
	return s, r, b
}

func TestDisablePersistenceFaultMatrix(t *testing.T) {
	for _, original := range []int{0, 1} {
		for _, phase := range []string{"prepared", "unknown", "disabled"} {
			for _, target := range []string{"database", "independent"} {
				t.Run(string(rune('0'+original))+"/"+phase+"/"+target, func(t *testing.T) {
					s, r, b := faultFixture(t, original)
					r.put = func(v Operation) error {
						if v.Status != phase {
							return nil
						}
						if target == "database" {
							return errors.New("注入 SQLITE_FULL")
						}
						p := filepath.Join(s.Directory, v.ID+".json")
						if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
							return err
						}
						return os.Mkdir(p, 0700) // AtomicWrite must not replace a directory.
					}
					v, err := s.Disable(context.Background(), b, "org.game", true)
					want := 0
					if phase == "disabled" {
						want = 1
					}
					if err == nil || len(b.sent) != want {
						t.Fatal(v, err, b.sent)
					}
					// Restart and retry without the fault: surviving database evidence
					// must prevent a second disable, including a file-only write failure.
					r.put = nil
					if phase == "prepared" && target == "database" {
						if len(r.rows) != 0 {
							t.Fatal("首次稽核失敗卻保存成功")
						}
						return // Nothing was prepared or sent; a fresh consent may retry.
					}
					reopened := &Service{Directory: s.Directory, Records: r}
					if _, err = reopened.Disable(context.Background(), b, "org.game", true); err == nil || len(b.sent) != want {
						t.Fatal("中斷後重送", err, b.sent)
					}
				})
			}
		}
	}
}

func TestDisableChecksAndReadbackFaultMatrix(t *testing.T) {
	for _, change := range []string{"device", "session", "user", "install", "foreground", "unknown", "capability", "inspect-error", "readback"} {
		t.Run(change, func(t *testing.T) {
			s, _, b := faultFixture(t, 0)
			b.inspect = func(n int, state *State) error {
				if change == "readback" {
					if n == 3 {
						return errors.New("斷線")
					}
					return nil
				}
				if n != 2 {
					return nil
				}
				switch change {
				case "device":
					state.Device = "other"
				case "session":
					state.Session = "other"
				case "user":
					state.User = 10
				case "install":
					state.Install = "updated"
				case "foreground":
					state.Foreground = true
				case "unknown":
					state.ForegroundKnown = false
				case "capability":
					state.DefaultSupported = false
				case "inspect-error":
					return errors.New("撤銷授權")
				}
				return nil
			}
			v, err := s.Disable(context.Background(), b, "org.game", true)
			want := 0
			if change == "readback" {
				want = 1
			}
			if err == nil || len(b.sent) != want || (want == 1 && v.Status != "unknown") {
				t.Fatal(v, err, b.sent)
			}
		})
	}
}

func TestNoDispatchAfterPersistenceCancellation(t *testing.T) {
	for _, restoring := range []bool{false, true} {
		s, r, b := faultFixture(t, 0)
		ctx, cancel := context.WithCancel(context.Background())
		if restoring {
			v := fixtureOperation()
			b.state.Enabled = 3
			r.put = func(Operation) error { cancel(); return nil }
			if _, err := s.Restore(ctx, b, v, true); !errors.Is(err, context.Canceled) || len(b.sent) != 0 {
				t.Fatal(err, b.sent)
			}
		} else {
			r.put = func(v Operation) error {
				if v.Status == "unknown" {
					cancel()
				}
				return nil
			}
			if _, err := s.Disable(ctx, b, "org.game", true); !errors.Is(err, context.Canceled) || len(b.sent) != 0 {
				t.Fatal(err, b.sent)
			}
		}
		cancel()
	}
}

func TestRestorePersistenceAndReadbackFaultMatrix(t *testing.T) {
	for _, original := range []int{0, 1} {
		for _, phase := range []string{"file-before", "database-before", "inspect-before", "readback", "database-after"} {
			t.Run(string(rune('0'+original))+"/"+phase, func(t *testing.T) {
				s, r, b := faultFixture(t, original)
				v := fixtureOperation()
				v.Original = original
				if err := s.save(context.Background(), v); err != nil {
					t.Fatal(err)
				}
				b.state.Enabled = 3
				b.state.Usable = false
				switch phase {
				case "file-before":
					p := filepath.Join(s.Directory, v.ID+".json")
					if err := os.Remove(p); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(p, 0700); err != nil {
						t.Fatal(err)
					}
				case "database-before", "database-after":
					r.put = func(v Operation) error {
						if (phase == "database-before" && v.Status == "restoring") || (phase == "database-after" && v.Status == "restored") {
							return errors.New("注入磁碟寫入失敗")
						}
						return nil
					}
				case "inspect-before", "readback":
					b.inspect = func(n int, state *State) error {
						if (phase == "inspect-before" && n == 2) || (phase == "readback" && n == 3) {
							return errors.New("斷線")
						}
						return nil
					}
				}
				got, err := s.Restore(context.Background(), b, v, true)
				want := 0
				if phase == "readback" || phase == "database-after" {
					want = 1
				}
				if err == nil || len(b.sent) != want || (want == 1 && b.sent[0] != original) {
					t.Fatal(got, err, b.sent)
				}
				// A failed readback/commit cannot be recorded as restored in both copies.
				if want == 1 {
					rows, err := s.Load()
					if err != nil || len(rows) != 1 || Closed(rows[0]) {
						t.Fatal(rows, err)
					}
				}
			})
		}
	}
}

func TestBothRecoveryCopiesUnavailablePreservesEvidence(t *testing.T) {
	for _, mode := range []string{"corrupt", "unwritable"} {
		t.Run(mode, func(t *testing.T) {
			s, r, b := faultFixture(t, 0)
			v := fixtureOperation()
			if err := s.save(context.Background(), v); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(s.Directory, v.ID+".json")
			proof := []byte("損毀復原檔，不可覆蓋")
			if mode == "corrupt" {
				if err := os.WriteFile(path, proof, 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(path, "evidence.txt"), proof, 0600); err != nil {
					t.Fatal(err)
				}
			}
			r.fail = true
			if _, err := s.Reconcile(context.Background()); err == nil {
				t.Fatal("接受雙份不可用")
			}
			if mode == "corrupt" {
				if err := s.UseIndependent(); err == nil {
					t.Fatal("損毀檔卻切換成功")
				}
			} else {
				b.state.Enabled = 3
				if _, err := s.Restore(context.Background(), b, v, true); err == nil {
					t.Fatal("不可寫仍還原")
				}
				path = filepath.Join(path, "evidence.txt")
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != string(proof) || len(b.sent) != 0 {
				t.Fatal("證據遭改動或派發", string(got), err, b.sent)
			}
		})
	}
}

func TestFourRestoreStateMachinesShareDeadline(t *testing.T) {
	services := make([]*Service, 4)
	backends := make([]*faultBackend, 4)
	operations := make([]Operation, 4)
	for i := range services {
		s, _, b := faultFixture(t, i%2)
		v := fixtureOperation()
		v.Original = i % 2
		if err := s.save(context.Background(), v); err != nil {
			t.Fatal(err)
		}
		b.state.Enabled = 3
		services[i], backends[i], operations[i] = s, b, v
	}
	// Start the budget only after fixture I/O; this is not a wall-clock performance test.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	backends[1].set = func(actual context.Context, value int) error {
		if actual != ctx {
			t.Fatal("狀態機更換關閉預算")
		}
		<-actual.Done() // Sent, but no readback: must remain pending.
		return actual.Err()
	}
	for i, s := range services {
		v, err := s.Restore(ctx, backends[i], operations[i], true)
		if i == 0 {
			if err != nil || v.Status != "restored" || len(backends[i].sent) != 1 {
				t.Fatal(v, err, backends[i].sent)
			}
		} else {
			if err == nil {
				t.Fatal("逾期仍成功", i, v)
			}
			want := 0
			if i == 1 {
				want = 1
			}
			if len(backends[i].sent) != want {
				t.Fatal("逾期後新增副作用", i, backends[i].sent)
			}
		}
		rows, err := s.Load()
		if err != nil || len(rows) != 1 || Closed(rows[0]) != (i == 0) {
			t.Fatal(i, rows, err)
		}
	}
}
