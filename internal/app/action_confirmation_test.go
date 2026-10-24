package app

import (
	"encoding/json"
	"testing"
)

func TestActionConfirmationPinsConnectionAndRules(t *testing.T) {
	for _, kind := range []string{"root-memory", "rule-arm"} {
		t.Run(kind, func(t *testing.T) {
			a := nameBrowserFixture(t)
			if err := a.prepareAction(Command{Kind: "prepare-" + kind, Serial: "one", Package: "org.example.game"}); err == nil {
				t.Fatal("僅瀏覽不應授權監測操作")
			}
			a.mu.Lock()
			a.workers["one"] = a.browsers["one"]
			a.mu.Unlock()
			defer func() { a.mu.Lock(); delete(a.workers, "one"); a.mu.Unlock() }()
			if err := a.prepareAction(Command{Kind: "prepare-" + kind, Serial: "one", Package: "org.example.game"}); err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			p := a.features.proof
			a.mu.Unlock()
			if p == nil || p.Connection == "" || p.Identity.Serial != "one" {
				t.Fatal("未固定目標")
			}
			target, _, err := a.stopTarget("one")
			if err != nil {
				t.Fatal(err)
			}
			a.mu.Lock()
			if err = a.checkActionTargetLocked(target, p); err != nil {
				a.mu.Unlock()
				t.Fatal(err)
			}
			if kind == "rule-arm" {
				p.RuleFingerprint = "changed"
				if a.checkActionTargetLocked(target, p) == nil {
					a.mu.Unlock()
					t.Fatal("沿用變更前規則同意")
				}
				encoded, _ := json.Marshal(a.settings.Rules[scope(p.Identity)])
				p.RuleFingerprint = string(encoded)
			}
			v := a.views["one"]
			v.Connection = "changed"
			a.views["one"] = v
			a.mu.Unlock()
			if err = a.confirmFeature(Command{Text: p.Token, Confirmed: true}); err == nil {
				t.Fatal("換連線後仍接受")
			}
			a.mu.Lock()
			pending := a.features.Confirmation
			a.mu.Unlock()
			if pending != nil {
				t.Fatal("token未消耗")
			}
		})
	}
}

func TestActionPreparationDoesNotRunMaintenanceWithoutConfirmation(t *testing.T) {
	a, err := Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err = a.prepareAction(Command{Kind: "prepare-reclaim"}); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	p := a.features.Confirmation
	a.mu.Unlock()
	if p == nil || p.Kind != "reclaim" {
		t.Fatal("缺少準備對話框")
	}
	if err = a.confirmFeature(Command{Text: p.Token}); err == nil {
		t.Fatal("未確認仍執行")
	}
	if err = a.confirmFeature(Command{Text: p.Token, Confirmed: true}); err == nil {
		t.Fatal("重送消耗過的token")
	}
}
