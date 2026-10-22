package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func TestCorruptDatabaseStartsRescueWithoutOverwriting(t *testing.T) {
	dir := t.TempDir()
	a, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	op := playstore.Operation{Format: 1, ID: playstore.NewID(), Device: "phone", Session: "old-session", User: 0, Install: "installed-store", Game: "org.example.game", Original: 0, Status: "disabled", At: time.Now()}
	if err = a.db.Put(context.Background(), "store-operation", op.ID, op); err != nil {
		t.Fatal(err)
	}
	if err = a.refreshRecovery(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err = a.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "history.db")
	broken := []byte("這是故障測試資料，不是 SQLite；不可覆寫。")
	if err = os.WriteFile(path, broken, 0600); err != nil {
		t.Fatal(err)
	}
	a, err = Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if a.databaseError == "" || a.db != nil || a.executor.DB != nil || a.recovery.Records != nil || !a.executor.Emergency.Load() {
		t.Fatal("未隔離故障資料庫")
	}
	if len(a.pending) != 1 || a.pending[0].Original != 0 || len(a.storeAuthorizations) != 0 {
		t.Fatal("獨立證據遺失或自動恢復授權")
	}
	for _, kind := range []string{"prepare-stop", "confirm-stop", "prepare-store-disable", "game-start", "track", "history", "events", "play-name"} {
		if err = a.command(Command{Kind: kind}); err == nil {
			t.Fatalf("救援模式未禁止 %s", kind)
		}
	}
	if err = a.command(Command{Kind: "export-recovery", Text: op.ID}); err != nil {
		t.Fatal(err)
	}
	if err = a.writeSample(context.Background(), store.Sample{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, broken) {
		t.Fatal("故障原件被覆寫", err)
	}
	// No ADB runner is configured or called: merely loading trusted evidence
	// must not be interpreted as consent to restore on a real device.
	if _, err := os.Stat(filepath.Join(dir, "recovery", op.ID+".txt")); err != nil {
		t.Fatal(err)
	}
}
