package appcontrol

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/store"
)

type records struct {
	values map[string]json.RawMessage
	fail   bool
}

func (r *records) Put(_ context.Context, kind, key string, v any) error {
	if r.fail {
		return fmt.Errorf("unavailable")
	}
	if r.values == nil {
		r.values = map[string]json.RawMessage{}
	}
	b, e := json.Marshal(v)
	r.values[key] = b
	return e
}
func (r *records) ListRecords(context.Context, string, int) (map[string]json.RawMessage, error) {
	return r.values, nil
}

type backend struct {
	state   State
	writes  []int
	unknown bool
}

func (b *backend) Inspect(context.Context, string) (State, error) { return b.state, nil }
func (b *backend) Set(_ context.Context, _ string, v int) error {
	b.writes = append(b.writes, v)
	b.state.Enabled = v
	if b.unknown {
		return fmt.Errorf("result unknown")
	}
	return nil
}
func TestSQLiteEnableEvidenceSurvivesReopen(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "history.db")
	db, e := store.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	s := Service{Directory: filepath.Join(dir, "app-control"), Records: db}
	b := &backend{state: State{Device: "device", Session: "first", Install: "install", User: 10, Enabled: 4}}
	op, e := s.Enable(ctx, b, "org.example.app", true)
	if e != nil || op.Status != "enabled" || op.Action != "enable" || op.Original != 4 {
		db.Close()
		t.Fatalf("enable %+v: %v", op, e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	db, e = store.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	reopened := Service{Directory: s.Directory, Records: db}
	items, e := reopened.Reconcile(ctx)
	if e != nil || len(items) != 1 || items[0] != op || len(b.writes) != 1 {
		t.Fatalf("reopened evidence %+v: %v", items, e)
	}
	changed := op
	changed.Action = ""
	if e = db.Put(ctx, "app-control", op.ID, changed); e == nil {
		t.Fatal("immutable action was overwritten")
	}
}

func TestPersistentDisableAndExactManualRestore(t *testing.T) {
	for _, original := range []int{0, 1} {
		t.Run(fmt.Sprint(original), func(t *testing.T) {
			ctx := context.Background()
			r := &records{}
			s := Service{Directory: t.TempDir(), Records: r}
			b := &backend{state: State{Device: "d", Session: "s", Install: "i", User: 0, Enabled: original}}
			op, e := s.Disable(ctx, b, "org.example.app", true)
			if e != nil || op.Status != "disabled" || !reflect.DeepEqual(b.writes, []int{3}) {
				t.Fatalf("disable %+v %v", op, e)
			}
			reopened := Service{Directory: s.Directory, Records: r}
			items, e := reopened.Reconcile(ctx)
			if e != nil || len(items) != 1 || items[0].Status != "disabled" || len(b.writes) != 1 {
				t.Fatal("persistent state lost")
			}
			b.state.Session = "new-connection"
			if _, e = reopened.Restore(ctx, b, op.ID, true); e != nil || !reflect.DeepEqual(b.writes, []int{3, original}) {
				t.Fatalf("restore %v %v", b.writes, e)
			}
		})
	}
}
func TestDisableFailureNeverBlindlyRepeatsOrOverwritesEvidence(t *testing.T) {
	ctx := context.Background()
	r := &records{}
	s := Service{Directory: t.TempDir(), Records: r}
	b := &backend{state: State{Device: "d", Session: "s", Install: "i", Enabled: 0}, unknown: true}
	op, e := s.Disable(ctx, b, "org.example.app", true)
	if e == nil || op.Status != "unknown" {
		t.Fatal("unknown not retained")
	}
	if _, e = s.Disable(ctx, b, "org.example.app", true); e == nil || len(b.writes) != 1 {
		t.Fatal("blind retry")
	}
	b.unknown = false
	b.state.Install = "reinstalled"
	if _, e = s.Restore(ctx, b, op.ID, true); e == nil || len(b.writes) != 1 {
		t.Fatal("different installation restored")
	}
	if e = os.WriteFile(filepath.Join(s.Directory, op.ID+".json"), []byte(`{}`), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Reconcile(ctx); e == nil {
		t.Fatal("corrupt file ignored")
	}
}
func TestNoConsentOrDurableWriteMeansNoSideEffect(t *testing.T) {
	ctx := context.Background()
	r := &records{fail: true}
	s := Service{Directory: t.TempDir(), Records: r}
	b := &backend{state: State{Device: "d", Session: "s", Install: "i", Enabled: 1}}
	if _, e := s.Disable(ctx, b, "org.example.app", false); e == nil {
		t.Fatal("missing consent")
	}
	if _, e := s.Disable(ctx, b, "org.example.app", true); e == nil || len(b.writes) > 0 {
		t.Fatal("write failure bypassed")
	}
}

func TestExplicitEnableAndUnknownReadOnlyCheck(t *testing.T) {
	for _, original := range []int{2, 3, 4} {
		t.Run(fmt.Sprint(original), func(t *testing.T) {
			ctx := context.Background()
			r := &records{}
			s := Service{Directory: t.TempDir(), Records: r}
			b := &backend{state: State{Device: "d", Session: "s", Install: "i", Enabled: original}, unknown: true}
			op, err := s.Enable(ctx, b, "org.example.app", true)
			if err == nil || op.Status != "unknown" || op.Action != "enable" || op.Original != original || !reflect.DeepEqual(b.writes, []int{1}) {
				t.Fatal(op, err, b.writes)
			}
			if _, err = s.Enable(ctx, b, "org.example.app", true); err == nil || len(b.writes) != 1 {
				t.Fatal("未知結果不能重送", err)
			}
			if _, err = s.Restore(ctx, b, op.ID, true); err == nil {
				t.Fatal("明確啟用不可當作原值復原")
			}
			b.state.Install = "other"
			if _, err = s.CheckEnable(ctx, b, op.ID, true); err == nil {
				t.Fatal("不可核對另一安裝")
			}
			b.state.Install, b.state.Session = "i", "new"
			checked, err := s.CheckEnable(ctx, b, op.ID, true)
			if err != nil || checked.Status != "enabled" || !checked.Closed() || len(b.writes) != 1 {
				t.Fatal("核對不得再次 Set", checked, err, b.writes)
			}
		})
	}
}

func TestEnableUnchangedCanCloseWithoutBlindRetry(t *testing.T) {
	ctx := context.Background()
	s := Service{Directory: t.TempDir(), Records: &records{}}
	b := &backend{state: State{Device: "d", Session: "s", Install: "i", Enabled: 3}, unknown: true}
	op, _ := s.Enable(ctx, b, "org.example.app", true)
	b.state.Enabled = 3
	checked, err := s.CheckEnable(ctx, b, op.ID, true)
	if err != nil || checked.Status != "aborted" || len(b.writes) != 1 {
		t.Fatal(checked, err)
	}
	b.unknown = false
	if op, err = s.Enable(ctx, b, "org.example.app", true); err != nil || op.Status != "enabled" || len(b.writes) != 2 {
		t.Fatal(op, err)
	}
}

func TestEnableRequiresConsentAndDurableEvidence(t *testing.T) {
	s := Service{Directory: t.TempDir(), Records: &records{fail: true}}
	b := &backend{state: State{Device: "d", Session: "s", Install: "i", Enabled: 3}}
	for _, consent := range []bool{false, true} {
		if _, err := s.Enable(context.Background(), b, "org.example.app", consent); err == nil || len(b.writes) != 0 {
			t.Fatal("同意或耐久寫入失敗不可 Set", err)
		}
	}
}
