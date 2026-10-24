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

func TestIndependentOriginIsDurableAndLegacyGameStillRequiresGame(t *testing.T) {
	s := &Service{Directory: t.TempDir(), Records: &records{}}
	b := &backend{state: State{Device: "fake", Session: "connection", Install: "same", Installed: true, Usable: true, ForegroundKnown: true, DefaultSupported: true}}
	if _, err := s.Disable(context.Background(), b, "", true); err == nil {
		t.Fatal("遊戲入口缺少遊戲仍派發")
	}
	if _, err := s.DisableIndependent(context.Background(), b, false); err == nil || len(b.sent) != 0 {
		t.Fatal("沒有同意仍派發")
	}
	op, err := s.DisableIndependent(context.Background(), b, true)
	if err != nil || !op.Independent() || op.Game != "" || op.Status != "disabled" {
		t.Fatal(op, err)
	}
	loaded, err := s.Load()
	if err != nil || len(loaded) != 1 || !sameEvidence(loaded[0], op) {
		t.Fatal(loaded, err)
	}
	other := op
	other.Origin = ""
	if sameEvidence(op, other) {
		t.Fatal("操作來源未納入原始證據")
	}
	other = op
	other.Game = "org.fake.game"
	if valid(other) {
		t.Fatal("獨立操作捏造遊戲")
	}
	if _, err := s.Restore(context.Background(), b, op, true); err != nil || b.state.Enabled != 0 {
		t.Fatal(err)
	}
}
