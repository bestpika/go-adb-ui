package playstore

import (
	"context"
	"fmt"
)

// CheckIndependentEnabled closes a manual operation after an external enable.
// It never calls Set and never changes game-linked restoration policy. Original
// evidence is retained even when the external enabled value differs from it.
func (s *Service) CheckIndependentEnabled(ctx context.Context, b Backend, expected Operation, enabled int, consent bool) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !consent || !valid(expected) || expected.Action != "" || !expected.Independent() || Closed(expected) || (enabled != 0 && enabled != 1) {
		return expected, fmt.Errorf("缺少有效的當次手動啟用核對授權")
	}
	operations, err := s.reconcile(ctx)
	if err != nil {
		return expected, err
	}
	var current Operation
	for _, candidate := range operations {
		if candidate.ID == expected.ID && sameEvidence(candidate, expected) && !Closed(candidate) {
			current = candidate
			break
		}
	}
	if current.ID == "" {
		return expected, fmt.Errorf("原商店紀錄已改變，請重新核對")
	}
	before, err := b.Inspect(ctx)
	if err != nil {
		return current, err
	}
	if !same(before, current, false) || before.Session == "" || before.Enabled != enabled || !before.Usable {
		return current, fmt.Errorf("手機啟用狀態或安裝身分已改變，未結案")
	}
	after, err := b.Inspect(ctx)
	if err != nil {
		return current, err
	}
	if before != after {
		return current, fmt.Errorf("手機啟用核對前後不一致，未結案")
	}
	if err := ctx.Err(); err != nil {
		return current, err
	}
	current.Status = "restored"
	current.Detail = "核對手機已為原始啟用值；未送出變更指令"
	if enabled != current.Original {
		current.Status = "aborted"
		current.Detail = "已由手機啟用，舊停用操作結案；保留外部啟用值，未還原原值或送出變更指令"
	}
	if s.Records == nil {
		return current, s.file(current)
	}
	return current, s.save(ctx, current)
}
