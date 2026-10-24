package playstore

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
)

type recordReader interface {
	ListRecords(context.Context, string, int) (map[string]json.RawMessage, error)
}

// Reconcile never sends an Android command. Divergent progress is unknown, not success.
func (s *Service) Reconcile(ctx context.Context) ([]Operation, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reconcile(ctx)
}

func sameEvidence(a, b Operation) bool {
	return a.Format == b.Format && a.ID == b.ID && a.Device == b.Device && a.User == b.User && a.Session == b.Session && a.Install == b.Install && a.Game == b.Game && a.Origin == b.Origin && a.Action == b.Action && a.Original == b.Original && a.Installation == b.Installation && a.At.Equal(b.At)
}

func (s *Service) reconcile(ctx context.Context) ([]Operation, error) {
	files, err := s.Load()
	if err != nil {
		return nil, err
	}
	r, ok := s.Records.(recordReader)
	if !ok {
		return files, nil
	}
	rows, err := r.ListRecords(ctx, "store-operation", 10000)
	if err != nil {
		return nil, err
	}
	merged := make(map[string]Operation, len(rows)+len(files))
	for key, raw := range rows {
		var v Operation
		if err = json.Unmarshal(raw, &v); err != nil || !valid(v) || key != v.ID {
			return nil, fmt.Errorf("資料庫商店復原欄位無效，禁止變更")
		}
		merged[key] = v
	}
	for _, f := range files {
		if db, found := merged[f.ID]; found {
			if !sameEvidence(db, f) {
				return nil, fmt.Errorf("雙份復原原始證據衝突，禁止自動覆寫：%s", f.ID)
			}
			if db.Status != f.Status || db.Detail != f.Detail {
				f.Status = "unknown"
				f.Detail = "雙份進度不同；僅允許當次同意後核對精確復原"
			}
		}
		merged[f.ID] = f
	}
	out := make([]Operation, 0, len(merged))
	for _, v := range merged {
		if err = s.save(ctx, v); err != nil {
			return nil, fmt.Errorf("雙份復原對帳未完成：%w", err)
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}
