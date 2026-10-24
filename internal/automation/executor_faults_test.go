package automation

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func TestStopPersistenceFaultMatrix(t *testing.T) {
	for _, tc := range []struct {
		name, trigger  string
		timeout, abort bool
		sends          int
		events         int
	}{
		{name: "prepared_full", trigger: "BEFORE INSERT ON events WHEN NEW.kind='force-stop'", events: 0},
		{name: "aborted_result_full", trigger: "BEFORE UPDATE ON events WHEN NEW.result='aborted'", abort: true, events: 1},
		{name: "success_result_full", trigger: "BEFORE UPDATE ON events WHEN NEW.result='success'", sends: 1, events: 1},
		{name: "unknown_result_full", trigger: "BEFORE UPDATE ON events WHEN NEW.result='unknown'", timeout: true, sends: 1, events: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history.db")
			db, err := store.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			control, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			defer control.Close()
			// Only this test's database is modified; the error text represents a
			// controlled write failure, not an actual full disk.
			if _, err = control.Exec("CREATE TRIGGER injected_fault " + tc.trigger + " BEGIN SELECT RAISE(ABORT,'injected SQLITE_FULL'); END"); err != nil {
				t.Fatal(err)
			}
			f := &stopRunner{timeout: tc.timeout}
			a, request := faultStopRequest(t, f)
			callbacks := 0
			x := &Executor{DB: db, OnAuditError: func(error) { callbacks++ }}
			checks := 0
			request.Guard = func(context.Context) error {
				checks++
				if tc.abort && checks > 1 {
					return fmt.Errorf("確認後保護狀態改變")
				}
				return nil
			}
			if err = x.Run(context.Background(), request); err == nil || !x.Emergency.Load() || callbacks != 1 || f.sent != tc.sends {
				t.Fatalf("err=%v emergency=%v callbacks=%d sends=%d", err, x.Emergency.Load(), callbacks, f.sent)
			}
			if err = x.Run(context.Background(), request); err == nil || f.sent != tc.sends {
				t.Fatal("audit failure permitted another dispatch", err, f.sent)
			}
			if err = db.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := store.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			events, err := reopened.RecentStops(context.Background(), a.Identity.ID, a.Identity.User, time.Now().Add(-time.Hour), 0)
			if err != nil || len(events) != tc.events {
				t.Fatal(events, err)
			}
			if len(events) == 1 && events[0].Result != "prepared" {
				t.Fatal("failed result write falsely finalized evidence", events)
			}
		})
	}
}

func faultStopRequest(t *testing.T, runner *stopRunner) (*device.Android, Stop) {
	t.Helper()
	a := &device.Android{Client: adb.New("fake-only-never-executed", runner), Serial: "fixture"}
	var err error
	a.Identity, err = a.ReadIdentity(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	a.Identity.Session = "fixture-session"
	p, err := a.Package(context.Background(), "org.example.app")
	if err != nil {
		t.Fatal(err)
	}
	return a, Stop{Android: a, Package: p.Name, Install: p.Install, Confirmed: true, Guard: func(context.Context) error { return nil }}
}

func TestStopCancellationAfterPreparedNeverDispatches(t *testing.T) {
	db, err := store.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	f := &stopRunner{}
	_, request := faultStopRequest(t, f)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request.BeforeSend = func(_ context.Context, id int64) error {
		if id != 0 {
			cancel()
		}
		return nil
	}
	x := &Executor{DB: db}
	if err = x.Run(ctx, request); err == nil || f.sent != 0 {
		t.Fatal("cancelled prepared operation dispatched", err, f.sent)
	}
	events, err := db.Events(context.Background(), "", 100)
	if err != nil || len(events) != 1 || events[0].Result != "aborted" {
		t.Fatal("cancellation was not durably recorded as aborted", events, err)
	}
}
