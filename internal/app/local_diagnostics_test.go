package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocalDiagnosticsOnlyOwnedPath(t *testing.T) {
	dir := t.TempDir()
	a, err := Open(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err = a.command(Command{Kind: "local-diagnostics", Text: "ignored-arbitrary-path"}); err != nil {
		t.Fatal(err)
	}
	if a.localDiagnostic.LogError == "" {
		t.Fatal("missing log not shown")
	}
	if err = os.MkdirAll(filepath.Join(dir, "logs"), 0700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "logs", "application.log")
	if err = os.WriteFile(p, []byte("自製本機診斷\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// Both isolated and database-rescue modes permit this local read; neither touches ADB.
	a.databaseError = "自製資料庫故障"
	a.executor.Emergency.Store(true)
	if err = a.command(Command{Kind: "local-diagnostics"}); err != nil {
		t.Fatal(err)
	}
	d := a.localDiagnostic
	if d.Log != "自製本機診斷\r\n" || d.LogPath != p || !d.Emergency || d.LogError != "" {
		t.Fatalf("%+v", d)
	}
	a.publish()
	select {
	case s := <-a.Updates:
		if s.LocalDiagnostic != d {
			t.Fatal("snapshot missing diagnostics")
		}
	default:
		t.Fatal("missing snapshot")
	}
}
