package playstore

import (
	"context"
	"fmt"
	"time"
)

// Enable explicitly enables an externally disabled store, without claiming restoration.
func (s *Service) Enable(ctx context.Context, b Backend, consent bool) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var op Operation
	if !consent {
		return op, fmt.Errorf("缺少當次商店啟用授權")
	}
	all, err := s.reconcile(ctx)
	if err != nil {
		return op, err
	}
	st, err := b.Inspect(ctx)
	if err != nil {
		return op, err
	}
	if st.Device == "" || st.Session == "" || st.Install == "" || !st.Installed || st.Hidden || st.Suspended || !st.ForegroundKnown || st.Foreground || !st.DefaultSupported || st.Enabled < 2 || st.Enabled > 4 {
		return op, fmt.Errorf("商店啟用狀態或能力不足")
	}
	for _, old := range all {
		if old.Device == st.Device && old.User == st.User && !Closed(old) {
			return op, fmt.Errorf("請先核對未結案商店紀錄")
		}
	}
	op = Operation{Format: 1, ID: NewID(), Device: st.Device, Session: st.Session, Install: st.Install, User: st.User, Original: st.Enabled, At: time.Now().UTC(), Origin: "independent", Action: "enable", Status: "prepared", Installation: st.Installation}
	if err = s.save(ctx, op); err != nil {
		return op, err
	}
	again, err := b.Inspect(ctx)
	if err != nil || again != st {
		return op, fmt.Errorf("商店啟用前狀態已變更：%v", err)
	}
	op.Status = "unknown"
	if err = s.save(ctx, op); err != nil {
		return op, err
	}
	if err = ctx.Err(); err != nil {
		return op, err
	}
	if err = b.Set(ctx, 1); err != nil {
		return op, err
	}
	after, err := b.Inspect(ctx)
	if err != nil || !same(after, op, true) || after.Enabled != 1 || !after.Usable {
		return op, fmt.Errorf("商店啟用結果未知，禁止自動重送")
	}
	op.Status = "enabled"
	return op, s.saveResult(ctx, op)
}

// CheckEnable only reads; a new confirmation is required after an aborted attempt.
func (s *Service) CheckEnable(ctx context.Context, b Backend, expected Operation, consent bool) (Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !consent || !valid(expected) || expected.Action != "enable" || Closed(expected) {
		return expected, fmt.Errorf("缺少商店啟用結果核對授權")
	}
	all, err := s.reconcile(ctx)
	if err != nil {
		return expected, err
	}
	var op Operation
	for _, v := range all {
		if v.ID == expected.ID && sameEvidence(v, expected) && !Closed(v) {
			op = v
			break
		}
	}
	if op.ID == "" {
		return expected, fmt.Errorf("商店啟用紀錄已改變")
	}
	st, err := b.Inspect(ctx)
	if err != nil {
		return op, err
	}
	if !same(st, op, false) || st.Session == "" || st.Hidden || st.Suspended || (st.Enabled == 1 && !st.Usable) {
		return op, fmt.Errorf("商店身分或安裝已改變")
	}
	again, err := b.Inspect(ctx)
	if err != nil || again != st {
		return op, fmt.Errorf("商店核對期間狀態已改變")
	}
	switch st.Enabled {
	case 1:
		op.Status = "enabled"
	case op.Original:
		op.Status = "aborted"
	default:
		return op, fmt.Errorf("商店啟用結果仍未知，不覆寫外部狀態")
	}
	if err = ctx.Err(); err != nil {
		return op, err
	}
	op.Detail = "兩次唯讀核對啟用結果，未重送變更"
	return op, s.save(ctx, op)
}
