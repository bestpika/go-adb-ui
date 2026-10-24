package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
)

// 共用單次憑證，不以介面的同意狀態代替固定目標核對。
func (a *Application) prepareAction(c Command) error {
	kind := strings.TrimPrefix(c.Kind, "prepare-")
	p := a.beginFeature(kind)
	if kind == "reclaim" {
		p.Title = "整理資料庫？"
		p.Lines = []string{"將停止監測、撤銷本次授權並回收資料庫空間。這不是清空歷史；不會啟用或停用手機 App。"}
		return a.showFeature(p)
	}
	target, parent, err := a.stopTarget(c.Serial)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	if err = target.Verify(ctx); err != nil {
		return err
	}
	p.Client, p.Identity = target.Client, target.Identity
	a.mu.Lock()
	p.Connection = a.views[c.Serial].Connection
	encoded, _ := json.Marshal(a.settings.Rules[scope(target.Identity)])
	a.mu.Unlock()
	if kind == "root-memory" {
		p.Title = "執行一次 root 唯讀查詢？"
		p.Packages = []string{c.Package}
		p.Lines = []string{fmt.Sprintf("裝置 %s · 使用者 %d\n套件 %s", c.Serial, p.Identity.User, c.Package), "可能要求手機 root 授權。只讀 RSS、換出與 zRAM0，每台至少間隔 60 秒；不執行 adb root、不改設定，也不作為停止依據。"}
	} else {
		p.Title = "啟用本次連線的自動停止？"
		p.RuleFingerprint = string(encoded)
		p.Lines = []string{fmt.Sprintf("裝置 %s · 使用者 %d\n連線 %s", c.Serial, p.Identity.User, p.Connection), "將依目前允許清單與規則停止安全背景 App，可能中斷通知、下載、播放或遺失未儲存資料。前景、系統、共用 UID 與受保護遊戲的原防護不變；設定或連線改變須重新確認。", "目前規則：" + p.RuleFingerprint}
	}
	return a.showFeature(p)
}

func (a *Application) confirmAction(p *featureProof) error {
	if p.Kind == "reclaim" {
		return a.reclaim(Command{Kind: "reclaim", Confirmed: true})
	}
	target, _, err := a.stopTarget(p.Identity.Serial)
	if err != nil {
		return err
	}
	a.mu.Lock()
	v := a.views[p.Identity.Serial]
	valid := a.client == p.Client && target.Client == p.Client && target.Identity == p.Identity && v.Identity == p.Identity && v.Connection == p.Connection && p.Connection != "" && a.closing == nil
	encoded, _ := json.Marshal(a.settings.Rules[scope(p.Identity)])
	a.mu.Unlock()
	if !valid {
		return fmt.Errorf("確認後裝置或連線已改變")
	}
	if p.Kind == "root-memory" {
		return a.rootMemory(Command{Kind: "root-memory", Serial: p.Identity.Serial, Package: p.Packages[0], Confirmed: true, actionProof: p})
	}
	if string(encoded) != p.RuleFingerprint {
		return fmt.Errorf("確認後規則已改變，未啟用")
	}
	return a.ruleCommand(Command{Kind: "rule-mode", Serial: p.Identity.Serial, Text: "armed", Confirmed: true, actionProof: p})
}

// 呼叫端持有 a.mu；在原操作防護邊界再核對固定憑證。
func (a *Application) checkActionTargetLocked(target *device.Android, p *featureProof) error {
	if p == nil {
		return nil
	}
	v := a.views[target.Serial]
	if a.client != p.Client || target.Client != p.Client || target.Identity != p.Identity || v.Identity != p.Identity || v.Connection == "" || v.Connection != p.Connection || a.closing != nil {
		return fmt.Errorf("當次確認目標已改變，未執行")
	}
	if p.Kind == "rule-arm" {
		encoded, _ := json.Marshal(a.settings.Rules[scope(p.Identity)])
		if string(encoded) != p.RuleFingerprint {
			return fmt.Errorf("確認後規則已改變，未啟用")
		}
	}
	return nil
}
