package playstore

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestResolveInstallationPreservesEvidenceAndRequiresNewConsent(t *testing.T) {
	for _, origin := range []string{"independent", "game", "enable"} {
		t.Run(origin, func(t *testing.T) {
			s := &Service{Directory: t.TempDir(), Records: &records{}}
			op := fixtureOperation()
			op.Installation = Installation{CodePath: "/data/app/old", FirstInstallTime: "first", UID: 10050, Version: "1"}
			if origin != "game" {
				op.Origin, op.Game = "independent", ""
			}
			if origin == "enable" {
				op.Action, op.Original, op.Status = "enable", 4, "unknown"
			}
			if err := s.file(op); err != nil {
				t.Fatal(err)
			}
			st := State{Device: op.Device, User: op.User, Session: "new-session", Install: "new-install", Enabled: 3, Installed: true, ForegroundKnown: true, DefaultSupported: true, Installation: op.Installation}
			st.Installation.Version, st.Installation.CodePath = "2", "/data/app/new"
			b := &backend{state: st}
			closed, err := s.ResolveInstallation(context.Background(), b, op, st, true)
			if err != nil || closed.Status != "aborted" || !sameEvidence(closed, op) || len(b.sent) != 0 || !strings.Contains(closed.Detail, "可能是一般更新") || !strings.Contains(closed.Detail, "未還原舊原值") {
				t.Fatal(closed, b.sent, err)
			}
			if _, err := s.Restore(context.Background(), b, op, true); err == nil {
				t.Fatal("舊安裝不可恢復到新安裝")
			}
			next, err := s.Enable(context.Background(), b, true)
			if err != nil || next.ID == op.ID || next.Original != 3 || next.Install != st.Install || next.Installation != st.Installation || len(b.sent) != 1 || b.sent[0] != 1 {
				t.Fatal("結案後應以目前安裝另建啟用紀錄", next, b.sent, err)
			}
		})
	}
}

func TestResolveInstallationRejectsStaleConsentAndSupportsLegacy(t *testing.T) {
	for _, mode := range []string{"legacy", "file-only", "no-consent", "same-install", "device", "user", "uninstalled", "changed", "cancelled", "persist", "evidence", "conflict"} {
		t.Run(mode, func(t *testing.T) {
			r := &records{}
			s := &Service{Directory: t.TempDir(), Records: r}
			op := fixtureOperation()
			if err := s.file(op); err != nil {
				t.Fatal(err)
			}
			b := &changingEnabledBackend{backend: backend{state: State{Device: op.Device, User: op.User, Session: "now", Install: "new", Installed: true, Enabled: 1, Usable: true}}, reads: 10}
			observed := b.state
			ctx := context.Background()
			switch mode {
			case "file-only":
				s.Records = nil
			case "same-install":
				b.state.Install, observed.Install = op.Install, op.Install
			case "device":
				b.state.Device, observed.Device = "other", "other"
			case "user":
				b.state.User++
				observed = b.state
			case "uninstalled":
				b.state.Installed, observed.Installed = false, false
			case "changed":
				b.reads = 0
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "persist":
				r.fail = true
			case "evidence":
				op.Original = 1 - op.Original
			case "conflict":
				other := op
				other.ID = NewID()
				if err := s.file(other); err != nil {
					t.Fatal(err)
				}
			}
			got, err := s.ResolveInstallation(ctx, b, op, observed, mode != "no-consent")
			if len(b.sent) != 0 {
				t.Fatal("安裝核對不可變更手機", b.sent)
			}
			rows, loadErr := s.Load()
			if loadErr != nil {
				t.Fatal(loadErr)
			}
			if mode == "legacy" || mode == "file-only" {
				if err != nil || !Closed(got) || !strings.Contains(got.Detail, "缺少舊版") {
					t.Fatal(got, err)
				}
			} else if err == nil || Closed(rows[0]) {
				t.Fatal("失敗不可結案", got, rows, err)
			}
		})
	}
}

func TestLegacyInstallationJSONRemainsOmitted(t *testing.T) {
	op := fixtureOperation()
	b, err := json.Marshal(op)
	if err != nil || strings.Contains(string(b), "Installation") {
		t.Fatal("舊紀錄不得補零欄位而改變校驗", string(b), err)
	}
	op.Installation = Installation{CodePath: "path", FirstInstallTime: "time", UID: 10050}
	b, err = json.Marshal(op)
	if err != nil || !strings.Contains(string(b), "Installation") {
		t.Fatal(string(b), err)
	}
	changed := op
	changed.Installation.UID++
	if sameEvidence(op, changed) {
		t.Fatal("可讀安裝證據不得改寫")
	}
}

func TestInstallationDifferenceDoesNotGuaranteeUpdateSource(t *testing.T) {
	old := fixtureOperation()
	old.Installation = Installation{CodePath: "old-path", FirstInstallTime: "first", UID: 10050, Version: "1", LastUpdateTime: "before"}
	for _, mode := range []string{"update", "reinstall", "path-only", "legacy"} {
		t.Run(mode, func(t *testing.T) {
			op := old
			current := State{Install: "new-install", Installation: old.Installation}
			want := "無法只依目前差異判定原因"
			switch mode {
			case "update":
				current.Installation.Version = "2"
				want = "可能是一般更新；這不是更新來源或安全性的保證"
			case "reinstall":
				current.Installation.UID++
				current.Installation.FirstInstallTime = "new-first"
				want = "可能重新安裝或還原過"
			case "path-only":
				current.Installation.CodePath = "new-path"
			case "legacy":
				op.Installation = Installation{}
				want = "缺少舊版或目前的詳細安裝資訊"
			}
			got := InstallationDifference(op, current)
			if !strings.Contains(got, want) || !strings.Contains(got, "舊安裝指紋："+op.Install) || !strings.Contains(got, "目前安裝指紋："+current.Install) {
				t.Fatal(got)
			}
			if mode != "update" && strings.Contains(got, "可能是一般更新") {
				t.Fatal("不可把資訊不足或其他變更當作一般更新", got)
			}
		})
	}
}
