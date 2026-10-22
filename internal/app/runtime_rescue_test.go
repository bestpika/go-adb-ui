package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func TestRuntimeDatabaseFaultRequiresExplicitIndependentSwitch(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	op := playstore.Operation{Format: 1, ID: playstore.NewID(), Device: "device", Session: "session", Install: "install", Game: "org.example.game", Original: 0, At: time.Now(), Status: "disabled"}
	if err = a.db.Put(a.ctx, "store-operation", op.ID, op); err != nil {
		t.Fatal(err)
	}
	if err = a.refreshRecovery(a.ctx); err != nil {
		t.Fatal(err)
	}
	a.storeAuthorizations[op.ID] = true
	if err = a.db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = a.writeSample(a.ctx, store.Sample{Started: time.Now()}); err == nil {
		t.Fatal("closed database accepted write")
	}
	if !a.databaseFailed() || !a.executor.Emergency.Load() || len(a.storeAuthorizations) != 0 {
		t.Fatal("fault did not revoke consent")
	}
	if err = a.refreshRecovery(a.ctx); err == nil {
		t.Fatal("silently fell back to independent records")
	}
	if err = a.command(Command{Kind: "rescue-independent"}); err == nil {
		t.Fatal("accepted missing confirmation")
	}
	if err = a.command(Command{Kind: "rescue-independent", Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	if len(a.pending) != 1 || a.pending[0].Original != 0 || a.recovery.Records != nil {
		t.Fatal("lost independent evidence")
	}
	if err = a.writeSample(a.ctx, store.Sample{}); err != nil {
		t.Fatal("live-only mode attempted database write")
	}
	if err = a.command(Command{Kind: "prepare-stop"}); err == nil {
		t.Fatal("rescue allowed stop")
	}
}

func TestCancellationIsNotDatabaseCorruption(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.databaseFault(context.Canceled)
	a.databaseFault(context.DeadlineExceeded)
	if a.databaseFailed() {
		t.Fatal("cancellation latched fault")
	}
	a.databaseFault(errors.New("disk full"))
	if !a.databaseFailed() {
		t.Fatal("disk error ignored")
	}
}
