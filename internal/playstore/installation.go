package playstore

import (
	"context"
	"fmt"
	"strings"
)

// Installation is readable evidence, separate from the unchanged install hash.
type Installation struct {
	CodePath, FirstInstallTime, Version, LastUpdateTime string
	UID                                                 int
}

func InstallationDifference(old Operation, current State) string {
	lines := []string{"商店安裝資訊與舊紀錄不同；不代表 Google 帳號或手機身分有問題。"}
	a, b := old.Installation, current.Installation
	if a == (Installation{}) || b == (Installation{}) {
		lines = append(lines, "缺少舊版或目前的詳細安裝資訊，無法判定是更新、重新安裝或輸出差異。")
		if b != (Installation{}) {
			lines = append(lines, fmt.Sprintf("目前版本資訊：%s\n目前最後更新時間：%s\n目前安裝路徑：%s\n目前首次安裝時間：%s\n目前套件 UID：%d", b.Version, b.LastUpdateTime, b.CodePath, b.FirstInstallTime, b.UID))
		}
	} else {
		if a.UID == b.UID && a.FirstInstallTime == b.FirstInstallTime && (a.Version != b.Version || a.LastUpdateTime != b.LastUpdateTime) {
			lines = append(lines, "套件 UID 與首次安裝時間相同，可能是一般更新；這不是更新來源或安全性的保證。")
		} else if a.UID != b.UID || a.FirstInstallTime != b.FirstInstallTime {
			lines = append(lines, "套件 UID 或首次安裝時間不同，可能重新安裝或還原過；請確認目前商店。")
		} else {
			lines = append(lines, "無法只依目前差異判定原因，請確認目前商店。")
		}
		for _, field := range []struct{ label, before, after string }{
			{"版本資訊", a.Version, b.Version},
			{"最後更新時間", a.LastUpdateTime, b.LastUpdateTime},
			{"安裝路徑", a.CodePath, b.CodePath},
			{"首次安裝時間", a.FirstInstallTime, b.FirstInstallTime},
			{"套件 UID", fmt.Sprint(a.UID), fmt.Sprint(b.UID)},
		} {
			if field.before != field.after {
				lines = append(lines, fmt.Sprintf("%s：%s → %s", field.label, field.before, field.after))
			}
		}
	}
	return strings.Join(append(lines, "舊安裝指紋："+old.Install, "目前安裝指紋："+current.Install), "\n")
}

// ResolveInstallation only closes obsolete evidence. It never restores or enables.
func (s *Service) ResolveInstallation(ctx context.Context, b Backend, expected Operation, observed State, consent bool) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !consent || !valid(expected) || Closed(expected) {
		return expected, fmt.Errorf("缺少安裝變更結案的當次確認")
	}
	all, err := s.reconcile(ctx)
	if err != nil {
		return expected, err
	}
	var op Operation
	count := 0
	for _, v := range all {
		if v.Device == expected.Device && v.User == expected.User && !Closed(v) {
			count++
			if sameEvidence(v, expected) {
				op = v
			}
		}
	}
	if count != 1 || op.ID == "" {
		return expected, fmt.Errorf("舊商店紀錄已改變或有衝突，未結案")
	}
	before, err := b.Inspect(ctx)
	if err != nil {
		return op, err
	}
	if before != observed || before.Device != op.Device || before.User != op.User || before.Session == "" || !before.Installed || before.Install == "" || before.Install == op.Install || before.Enabled < 0 || before.Enabled > 4 {
		return op, fmt.Errorf("目前商店與安裝變更確認不符，未結案")
	}
	after, err := b.Inspect(ctx)
	if err != nil {
		return op, err
	}
	if after != before {
		return op, fmt.Errorf("安裝變更核對前後不一致，未結案")
	}
	if err = ctx.Err(); err != nil {
		return op, err
	}
	op.Status = "aborted"
	op.Detail = "使用者確認安裝變更，舊責任結案；未還原舊原值、未變更目前商店。後續啟停必須重新確認。\n" + InstallationDifference(op, before)
	if s.Records == nil {
		return op, s.file(op)
	}
	return op, s.save(ctx, op)
}
