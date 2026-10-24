package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func TestReclaimSpaceAndEvidence(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "history.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	if err = s.Put(ctx, "proof", "pending", map[string]int{"Original": 0}); err != nil {
		t.Fatal(err)
	}
	id, err := s.Audit(ctx, Event{Device: "phone", Kind: "force-stop", Result: "prepared", Detail: "原始證據"})
	if err != nil {
		t.Fatal(err)
	}
	err = s.write(ctx, func() error {
		_, e := s.db.Exec(`WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<1000) INSERT INTO samples(device,user_id,session,package,started,completed,status) SELECT 'phone',0,hex(zeroblob(4096)),'',0,0,'valid' FROM n`)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = s.write(ctx, func() error { _, e := s.db.Exec("DELETE FROM samples"); return e }); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.reclaim(ctx, func(string) (uint64, error) { return 0, nil }); !errors.Is(err, ErrMaintenanceUnavailable) {
		t.Fatal(err)
	}
	before, after, err := s.reclaim(ctx, func(string) (uint64, error) { return 1 << 40, nil })
	if err != nil {
		t.Fatal(err)
	}
	if after >= before {
		t.Fatalf("no shrink %d -> %d", before, after)
	}
	var proof map[string]int
	if err = s.Get(ctx, "proof", "pending", &proof); err != nil || proof["Original"] != 0 {
		t.Fatal(proof, err)
	}
	events, err := s.Events(ctx, "phone", 10)
	if err != nil || len(events) != 1 || events[0].ID != id || events[0].Detail != "原始證據" {
		t.Fatal(events, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err = s.Reclaim(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
