package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/bestpika/go-adb-ui/internal/playstore"
)

func TestMixedBatchStoreSharesManualRecovery(t *testing.T) {
	for _, original := range []int{0, 1} {
		t.Run(fmt.Sprint(original), func(t *testing.T) {
			a, r := featureFixture(t)
			r.base.mu.Lock()
			r.base.phones["one"].enabled = original
			r.base.mu.Unlock()
			if err := a.prepareAppControl(Command{Serial: "one", Packages: []string{playstore.Package, "org.example.second"}}); err != nil {
				t.Fatal(err)
			}
			confirmNewFeature(t, a)
			waitFeature(t, a, func() bool { return !a.features.BatchRunning && len(a.features.Batch) == 2 })
			a.mu.Lock()
			results := slices.Clone(a.features.Batch)
			pending := slices.Clone(a.pending)
			controls := slices.Clone(a.features.Controls)
			a.mu.Unlock()
			if len(pending) != 1 || pending[0].Original != original || !pending[0].Independent() {
				t.Fatal(pending)
			}
			for _, row := range results {
				if row.Status != "success" {
					t.Fatal(results)
				}
			}
			for _, op := range controls {
				if op.Package == playstore.Package {
					t.Fatal("商店不得建立一般 App 紀錄", op)
				}
			}
			if err := a.prepareStore(Command{Kind: "prepare-store-enable", Serial: "one"}); err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			p := *a.storeConfirmation
			a.mu.Unlock()
			if p.Operation != pending[0].ID {
				t.Fatal("兩入口未共用證據", p)
			}
			if err := a.confirmStore(Command{Text: p.Token, Confirmed: true}); err != nil {
				t.Fatal(err)
			}
			r.base.mu.Lock()
			writes := slices.Clone(r.base.phones["one"].writes)
			r.base.mu.Unlock()
			if !slices.Equal(writes, []int{3, original}) {
				t.Fatal("未精確還原商店原值", writes)
			}
		})
	}
}

func TestMixedBatchUnknownStoreStopsRemainingApps(t *testing.T) {
	a, r := featureFixture(t)
	r.mu.Lock()
	r.failStore = true
	r.mu.Unlock()
	if err := a.prepareAppControl(Command{Serial: "one", Packages: []string{playstore.Package, "org.example.second"}}); err != nil {
		t.Fatal(err)
	}
	confirmNewFeature(t, a)
	waitFeature(t, a, func() bool { return !a.features.BatchRunning && len(a.features.Batch) == 2 })
	a.mu.Lock()
	results := slices.Clone(a.features.Batch)
	pending := slices.Clone(a.pending)
	a.mu.Unlock()
	if results[0].Status != "unknown" || results[1].Status != "skipped" || len(pending) != 1 || pending[0].Status != "unknown" {
		t.Fatal(results, pending)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.writes["org.example.second"]) != 0 {
		t.Fatal("前項未知仍派發後項")
	}
}

func TestStoreExternalEnableThroughBatchAndManualEntries(t *testing.T) {
	for _, batch := range []bool{false, true} {
		t.Run(fmt.Sprint(batch), func(t *testing.T) {
			a, r := featureFixture(t)
			r.base.mu.Lock()
			r.base.phones["one"].enabled = 4
			r.base.mu.Unlock()
			if batch {
				if err := a.prepareAppControl(Command{Kind: "prepare-app-enable", Serial: "one", Packages: []string{playstore.Package}}); err != nil {
					t.Fatal(err)
				}
				confirmNewFeature(t, a)
				waitFeature(t, a, func() bool { return !a.features.BatchRunning && len(a.features.Batch) == 1 })
			} else {
				if err := a.prepareStore(Command{Kind: "prepare-store-enable", Serial: "one"}); err != nil {
					t.Fatal(err)
				}
				a.mu.Lock()
				p := *a.storeConfirmation
				a.mu.Unlock()
				if err := a.confirmStore(Command{Text: p.Token, Confirmed: true}); err != nil {
					t.Fatal(err)
				}
			}
			ops, err := a.recovery.Reconcile(context.Background())
			if err != nil || len(ops) != 1 || ops[0].Action != "enable" || ops[0].Original != 4 || ops[0].Status != "enabled" {
				t.Fatal(ops, err)
			}
			r.base.mu.Lock()
			writes := slices.Clone(r.base.phones["one"].writes)
			r.base.mu.Unlock()
			if !slices.Equal(writes, []int{1}) {
				t.Fatal(writes)
			}
		})
	}
}

func TestStoreInstallationResolutionDoesNotReuseOldOriginal(t *testing.T) {
	for _, mode := range []string{"main", "recovery", "cancel", "connection", "changed"} {
		t.Run(mode, func(t *testing.T) {
			a, r := featureFixture(t)
			if err := a.prepareStore(Command{Kind: "prepare-store-independent", Serial: "one"}); err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			p := *a.storeConfirmation
			a.mu.Unlock()
			if err := a.confirmStore(Command{Text: p.Token, Confirmed: true}); err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			old := a.pending[0]
			a.mu.Unlock()
			r.base.mu.Lock()
			r.base.phones["one"].version = 2
			r.base.mu.Unlock()
			command := Command{Kind: "prepare-store-enable", Serial: "one"}
			if mode == "recovery" {
				command.Kind, command.Text = "prepare-store-restore", old.ID
			}
			if err := a.prepareStore(command); err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			p = *a.storeConfirmation
			a.mu.Unlock()
			if !p.ResolveInstall || p.Operation != old.ID || !strings.Contains(p.InstallChange, "版本資訊：1 → 2") || p.State.Install == old.Install {
				t.Fatal("未提供固定安裝變更確認", p)
			}
			if mode == "connection" {
				a.mu.Lock()
				v := a.views["one"]
				v.Connection += "-changed"
				a.views["one"] = v
				a.mu.Unlock()
			}
			if mode == "changed" {
				r.base.mu.Lock()
				r.base.phones["one"].version = 3
				r.base.mu.Unlock()
			}
			a.mu.Lock()
			a.message = "商店安裝身分已變更，請人工核對"
			a.mu.Unlock()
			err := a.confirmStore(Command{Text: p.Token, Confirmed: mode != "cancel"})
			wantSuccess := mode == "main" || mode == "recovery"
			if (err == nil) != wantSuccess {
				t.Fatal(mode, err)
			}
			a.mu.Lock()
			message := a.message
			a.mu.Unlock()
			if wantSuccess && !strings.Contains(message, "舊安裝紀錄已結案；未變更目前商店，請重新確認啟停") {
				t.Fatal("結案後應清除舊錯誤並提示重新確認", message)
			}
			r.base.mu.Lock()
			writes := slices.Clone(r.base.phones["one"].writes)
			r.base.mu.Unlock()
			if !slices.Equal(writes, []int{3}) {
				t.Fatal("安裝核對不得派發手機變更", writes)
			}
			ops, err := a.recovery.Reconcile(context.Background())
			if err != nil || len(ops) != 1 || ops[0].Original != old.Original || ops[0].Install != old.Install || ops[0].Installation != old.Installation || playstore.Closed(ops[0]) != wantSuccess {
				t.Fatal("舊證據應保留，只有確認成功才結案", ops, err)
			}
			if !wantSuccess {
				return
			}
			if err := a.prepareStore(Command{Kind: "prepare-store-enable", Serial: "one"}); err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			p = *a.storeConfirmation
			a.mu.Unlock()
			if p.ResolveInstall || p.Operation != "" || p.Original != 3 || p.State.Install == old.Install {
				t.Fatal("下一次須另建目前安裝的啟用確認", p)
			}
			if err := a.confirmStore(Command{Text: p.Token, Confirmed: true}); err != nil {
				t.Fatal(err)
			}
			r.base.mu.Lock()
			writes = slices.Clone(r.base.phones["one"].writes)
			r.base.mu.Unlock()
			if !slices.Equal(writes, []int{3, 1}) {
				t.Fatal("新確認應明確啟用，不還原舊值 0", writes)
			}
		})
	}
}

func TestStoreInstallationConflictRejectsBatchUntilResolved(t *testing.T) {
	a, r := featureFixture(t)
	if err := a.prepareAppControl(Command{Serial: "one", Packages: []string{playstore.Package}}); err != nil {
		t.Fatal(err)
	}
	confirmNewFeature(t, a)
	waitFeature(t, a, func() bool { return !a.features.BatchRunning && len(a.features.Batch) == 1 })
	r.base.mu.Lock()
	r.base.phones["one"].version = 2
	r.base.mu.Unlock()
	if err := a.prepareAppControl(Command{Kind: "prepare-app-enable", Serial: "one", Packages: []string{playstore.Package, "org.example.second"}}); err != nil {
		t.Fatal(err)
	}
	waitFeature(t, a, func() bool { return strings.Contains(a.message, "請先到商店頁核對並結束舊紀錄") })
	a.mu.Lock()
	confirmation := a.features.Confirmation
	a.mu.Unlock()
	r.mu.Lock()
	writes := slices.Clone(r.writes["org.example.second"])
	r.mu.Unlock()
	if confirmation != nil || len(writes) != 0 {
		t.Fatal("批次不得把安裝結案混作啟停", confirmation, writes)
	}
}
