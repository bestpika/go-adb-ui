package game

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/store"
)

func openTest(t *testing.T) (*Service, *store.Store) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	s, err := Open(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	return s, db
}
func TestSessionLifecycleAndRewardBlock(t *testing.T) {
	s, db := openTest(t)
	ctx := context.Background()
	if err := s.Start(ctx, "phone", 0, "conn", "org.example.game"); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(ctx, "phone", 0, "conn", "org.other.game"); err == nil {
		t.Fatal("second game accepted")
	}
	if err := s.Mark(ctx, "phone", 0, "old", "ad", ""); err == nil {
		t.Fatal("old connection accepted")
	}
	if err := s.Mark(ctx, "phone", 0, "conn", "reward-failed", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Mark(ctx, "phone", 0, "conn", "reward-ok", ""); err != nil {
		t.Fatal(err)
	}
	v := s.Snapshot()[0]
	if len(v.Blocks) != 1 {
		t.Fatal("success must not clear failure")
	}
	v.Current.Package = "mutated"
	delete(v.Blocks, "org.example.game")
	if s.Snapshot()[0].Current.Package != "org.example.game" || len(s.Snapshot()[0].Blocks) != 1 {
		t.Fatal("snapshot not isolated")
	}
	if err := s.ResetBlock(ctx, "phone", 0, "org.example.game", true); err == nil {
		t.Fatal("reset during active game")
	}
	// Reopening invalidates active authorizations and preserves the reward restriction.
	reopened, err := Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	v = reopened.Snapshot()[0]
	if v.Current.Status != "interrupted" || len(v.Blocks) != 1 {
		t.Fatal(v)
	}
	if err = reopened.ResetBlock(ctx, "phone", 0, "org.example.game", false); err == nil {
		t.Fatal("unconfirmed reset")
	}
	if err = reopened.ResetBlock(ctx, "phone", 0, "org.example.game", true); err != nil {
		t.Fatal(err)
	}
	if err = reopened.Start(ctx, "phone", 0, "new", "org.other.game"); err != nil {
		t.Fatal(err)
	}
	history, err := db.ListRecords(ctx, "game_session", 100)
	if err != nil || len(history) != 2 {
		t.Fatalf("history %d %v", len(history), err)
	}
	if err = reopened.End(ctx, "phone", 0, "old", true); err != nil {
		t.Fatal(err)
	}
	if reopened.Snapshot()[0].Current.Status != "active" {
		t.Fatal("old connection ended new game")
	}
	if err = reopened.End(ctx, "phone", 0, "new", false); err != nil {
		t.Fatal(err)
	}
	if reopened.Snapshot()[0].Current.Status != "ended" {
		t.Fatal("end not persisted")
	}
}
func TestIndependentUsersAndFault(t *testing.T) {
	s, db := openTest(t)
	ctx := context.Background()
	for _, user := range []int{0, 10} {
		if err := s.Start(ctx, "phone", user, "conn", "org.example.game"); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.Snapshot()) != 2 {
		t.Fatal("user scopes merged")
	}
	db.Close()
	if err := s.Mark(ctx, "phone", 0, "conn", "reward-failed", ""); err == nil {
		t.Fatal("closed database accepted")
	}
	if s.fault == nil {
		t.Fatal("missing fail-closed latch")
	}
	if err := s.End(ctx, "phone", 0, "conn", false); !errors.Is(err, s.fault) {
		t.Fatal(err)
	}
}
