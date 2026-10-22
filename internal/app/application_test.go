package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestIsolatedLifecycle(t *testing.T) {
	dir := t.TempDir()
	a, e := Open(dir, true)
	if e != nil {
		t.Fatal(e)
	}
	if !a.Send(Command{Kind: "scan"}) {
		t.Fatal("queue")
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case s := <-a.Updates:
			if s.Message != "" {
				if e = a.Close(); e != nil {
					t.Fatal(e)
				}
				return
			}
		case <-deadline:
			a.Close()
			t.Fatal("無隔離拒絕訊息")
		}
	}
}
func TestSingleInstance(t *testing.T) {
	dir := t.TempDir()
	release, e := Lock(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer release()
	if second, e := Lock(dir); e == nil {
		second()
		t.Fatal("允許雙開")
	}
	if _, e = os.Stat(filepath.Join(dir, "instance.lock")); e != nil {
		t.Fatal(e)
	}
}
