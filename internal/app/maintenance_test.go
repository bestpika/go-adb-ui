package app

import (
	"context"
	"strings"
	"testing"
)

func TestMaintenanceRequiresConsentAndKeepsEvidence(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err = a.command(Command{Kind: "reclaim"}); err == nil {
		t.Fatal("no consent accepted")
	}
	if err = a.db.Put(a.ctx, "proof", "pending", map[string]int{"Original": 0}); err != nil {
		t.Fatal(err)
	}
	if err = a.command(Command{Kind: "reclaim", Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	if !a.resumeBlocked || a.maintenanceCancel != nil || !strings.Contains(a.message, "整理完成") {
		t.Fatal(a.message)
	}
	var proof map[string]int
	if err = a.db.Get(a.ctx, "proof", "pending", &proof); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.mu.Lock()
	a.maintenanceCancel = cancel
	a.mu.Unlock()
	a.CancelMaintenance()
	if ctx.Err() != context.Canceled {
		t.Fatal("not cancelled")
	}
	a.mu.Lock()
	a.maintenanceCancel = nil
	a.mu.Unlock()
}
