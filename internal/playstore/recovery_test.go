package playstore

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

type records struct{ fail bool }

func (r *records) Put(context.Context, string, string, any) error {
	if r.fail {
		return fmt.Errorf("滿碟")
	}
	return nil
}

type backend struct {
	state State
	sent  []int
	fail  bool
}

func (b *backend) Inspect(context.Context) (State, error) { return b.state, nil }
func (b *backend) Set(_ context.Context, n int) error {
	b.sent = append(b.sent, n)
	if b.fail {
		return fmt.Errorf("逾時")
	}
	b.state.Enabled = n
	b.state.Usable = n == 0 || n == 1
	return nil
}
func TestExactRestore(t *testing.T) {
	for _, original := range []int{0, 1} {
		s := &Service{Directory: t.TempDir(), Records: &records{}}
		b := &backend{state: State{Device: "fake", Session: "one", Install: "same", User: 0, Enabled: original, Installed: true, Usable: true, ForegroundKnown: true, DefaultSupported: true}}
		v, e := s.Disable(context.Background(), b, "org.game", true)
		if e != nil || v.Status != "disabled" {
			t.Fatal(v, e)
		}
		loaded, e := s.Load()
		if e != nil || len(loaded) != 1 {
			t.Fatal(loaded, e)
		}
		b.state.Session = "two"
		v, e = s.Restore(context.Background(), b, loaded[0], true)
		if e != nil || v.Status != "restored" || b.state.Enabled != original {
			t.Fatal(v, e)
		}
		if b.sent[1] != original {
			t.Fatal("非精確還原")
		}
	}
}
func TestNoSendOnAuditFailure(t *testing.T) {
	s := &Service{Directory: t.TempDir(), Records: &records{fail: true}}
	b := &backend{state: State{Device: "fake", Session: "one", Install: "same", Installed: true, Usable: true, ForegroundKnown: true, DefaultSupported: true}}
	if _, e := s.Disable(context.Background(), b, "org.game", true); e == nil || len(b.sent) != 0 {
		t.Fatal("稽核失敗仍派發")
	}
}
func TestUnknownAndCorrupt(t *testing.T) {
	s := &Service{Directory: t.TempDir(), Records: &records{}}
	b := &backend{fail: true, state: State{Device: "fake", Session: "one", Install: "same", Installed: true, Usable: true, ForegroundKnown: true, DefaultSupported: true}}
	v, e := s.Disable(context.Background(), b, "org.game", true)
	if e == nil || v.Status != "unknown" || len(b.sent) != 1 {
		t.Fatal(v, e)
	}
	if _, e = s.Disable(context.Background(), b, "org.game", true); e == nil || len(b.sent) != 1 {
		t.Fatal("未知重送")
	}
	p := filepath.Join(s.Directory, v.ID+".json")
	if e = os.WriteFile(p, []byte("corrupt"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Load(); e == nil {
		t.Fatal("接受損毀檔")
	}
}
