package playstore

import (
	"context"
	"fmt"
	"slices"
	"testing"
)

func TestExternalStoreEnableAndNewDisable(t *testing.T) {
	for _, original := range []int{2, 3, 4} {
		t.Run(fmt.Sprint(original), func(t *testing.T) {
			s := &Service{Directory: t.TempDir(), Records: &records{}}
			b := &backend{state: State{Device: "fake", Session: "one", Install: "same", Enabled: original, Installed: true, ForegroundKnown: true, DefaultSupported: true}}
			op, err := s.Enable(context.Background(), b, true)
			if err != nil || op.Action != "enable" || op.Original != original || op.Status != "enabled" || !Closed(op) || !slices.Equal(b.sent, []int{1}) {
				t.Fatal(op, b.sent, err)
			}
			if _, err = s.Restore(context.Background(), b, op, true); err == nil || len(b.sent) != 1 {
				t.Fatal("啟用證據不可用來重新停用", err)
			}
			next, err := s.DisableIndependent(context.Background(), b, true)
			if err != nil || next.Original != 1 || next.ID == op.ID || next.Action != "" {
				t.Fatal("已結案啟用不可阻擋後續新授權", next, err)
			}
		})
	}
}

func TestStoreEnableUnknownIsReadOnlyChecked(t *testing.T) {
	for _, current := range []int{0, 1, 2, 3} {
		t.Run(fmt.Sprint(current), func(t *testing.T) {
			s := &Service{Directory: t.TempDir(), Records: &records{}}
			b := &backend{fail: true, state: State{Device: "fake", Session: "one", Install: "same", Enabled: 3, Installed: true, ForegroundKnown: true, DefaultSupported: true}}
			op, err := s.Enable(context.Background(), b, true)
			if err == nil || op.Status != "unknown" || len(b.sent) != 1 {
				t.Fatal(op, err)
			}
			if _, err = s.Enable(context.Background(), b, true); err == nil || len(b.sent) != 1 {
				t.Fatal("未知結果不得重送", err)
			}
			b.state.Enabled, b.state.Usable, b.state.Session = current, current <= 1, "reconnected"
			got, err := s.CheckEnable(context.Background(), b, op, true)
			if len(b.sent) != 1 {
				t.Fatal("唯讀核對送出變更")
			}
			if current == 1 && (err != nil || got.Status != "enabled") || current == 3 && (err != nil || got.Status != "aborted") || (current == 0 || current == 2) && err == nil {
				t.Fatal(got, err)
			}
		})
	}
}

func TestStoreEnableRefusesUnsafeOrUndurableState(t *testing.T) {
	for _, kind := range []string{"consent", "database", "hidden", "suspended", "foreground", "identity", "enabled"} {
		t.Run(kind, func(t *testing.T) {
			s := &Service{Directory: t.TempDir(), Records: &records{fail: kind == "database"}}
			b := &backend{state: State{Device: "fake", Session: "one", Install: "same", Enabled: 3, Installed: true, ForegroundKnown: true, DefaultSupported: true}}
			switch kind {
			case "hidden":
				b.state.Hidden = true
			case "suspended":
				b.state.Suspended = true
			case "foreground":
				b.state.Foreground = true
			case "identity":
				b.state.Install = ""
			case "enabled":
				b.state.Enabled = 1
			}
			if _, err := s.Enable(context.Background(), b, kind != "consent"); err == nil || len(b.sent) != 0 {
				t.Fatal("不安全或未耐久仍啟用", err, b.sent)
			}
		})
	}
}
