package playstore

import (
	"context"
	"fmt"
	"testing"
)

type changingEnabledBackend struct {
	backend
	reads int
}

func (b *changingEnabledBackend) Inspect(ctx context.Context) (State, error) {
	b.reads++
	if b.reads == 2 {
		b.state.Enabled = 3
	}
	return b.backend.Inspect(ctx)
}

func TestCheckIndependentEnabledPreservesExternalValueAndAllowsNewDisable(t *testing.T) {
	for _, original := range []int{0, 1} {
		for _, enabled := range []int{0, 1} {
			t.Run(fmt.Sprintf("%d-to-%d", original, enabled), func(t *testing.T) {
				s := &Service{Directory: t.TempDir(), Records: &records{}}
				b := &backend{state: State{Device: "fake", Session: "session", Install: "same", Enabled: original, Installed: true, Usable: true, ForegroundKnown: true, DefaultSupported: true}}
				old, err := s.DisableIndependent(context.Background(), b, true)
				if err != nil {
					t.Fatal(err)
				}
				b.state.Enabled, b.state.Usable = enabled, true
				got, err := s.CheckIndependentEnabled(context.Background(), b, old, enabled, true)
				if err != nil || !Closed(got) || got.Original != original || len(b.sent) != 1 || b.state.Enabled != enabled {
					t.Fatal("核對結案不可送啟用指令或修改原始證據", got, b.sent, err)
				}
				if (enabled == original && got.Status != "restored") || (enabled != original && got.Status != "aborted") {
					t.Fatal("外部啟用不得冒稱精確還原", got)
				}
				next, err := s.DisableIndependent(context.Background(), b, true)
				if err != nil || next.ID == old.ID || next.Original != enabled || fmt.Sprint(b.sent) != "[3 3]" {
					t.Fatal("新授權應以現在啟用值建立新停用紀錄", next, b.sent, err)
				}
			})
		}
	}
}

func TestCheckIndependentEnabledRejectsChangedProofAndSupportsFileRecovery(t *testing.T) {
	for _, mode := range []string{"no-consent", "install", "user", "game", "changed", "persist", "file-only"} {
		t.Run(mode, func(t *testing.T) {
			r := &records{}
			s := &Service{Directory: t.TempDir(), Records: r}
			v := fixtureOperation()
			v.Game, v.Origin = "", "independent"
			if mode == "game" {
				v.Game, v.Origin = "org.game", ""
			}
			if err := s.file(v); err != nil {
				t.Fatal(err)
			}
			b := &changingEnabledBackend{backend: backend{state: State{Device: v.Device, Session: "current", Install: v.Install, User: v.User, Enabled: 1, Installed: true, Usable: true}}}
			if mode != "changed" {
				b.reads = 10
			}
			if mode == "install" {
				b.state.Install = "other"
			}
			if mode == "user" {
				b.state.User++
			}
			if mode == "persist" {
				r.fail = true
			}
			if mode == "file-only" {
				s.Records = nil
			}
			got, err := s.CheckIndependentEnabled(context.Background(), b, v, 1, mode != "no-consent")
			if len(b.sent) != 0 {
				t.Fatal("唯讀核對不可送變更", b.sent)
			}
			if mode == "file-only" {
				if err != nil || !Closed(got) {
					t.Fatal(got, err)
				}
			} else {
				if err == nil {
					t.Fatal("未拒絕不可信核對", mode, got)
				}
				rows, e := s.Load()
				if e != nil || len(rows) != 1 || Closed(rows[0]) {
					t.Fatal("失敗應保留未結案復原", rows, e)
				}
			}
		})
	}
}
