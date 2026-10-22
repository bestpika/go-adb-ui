package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestEventFiltersAndCursor(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "events.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	at := time.Date(2026, 10, 21, 1, 0, 0, 0, time.UTC)
	detail := strings.Repeat("完整原因與原始採樣證據", 1000)
	for i := 0; i < 7; i++ {
		v := Event{At: at, Device: "phone", User: 0, Session: "connection", Package: "org.example.app", Kind: "force-stop", Result: "unknown", Detail: detail}
		switch i {
		case 3:
			v.Device = "other"
		case 4:
			v.User = 10
		case 5:
			v.Kind = "tcpip"
		case 6:
			v.At = at.Add(-48 * time.Hour)
		}
		if _, err := s.Audit(ctx, v); err != nil {
			t.Fatal(err)
		}
	}
	u := 0
	f := EventFilter{Device: "phone", User: &u, Package: "org.example.app", Kind: "force-stop", Result: "unknown", From: at.Add(-time.Hour), To: at.Add(time.Hour), Limit: 2}
	p, err := s.QueryEvents(ctx, f)
	if err != nil || len(p.Events) != 2 || p.NextID == 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if p.Events[0].ID != 3 || p.Events[0].Detail != detail || p.Events[0].Session != "connection" {
		t.Fatal("篩選或完整證據遺失")
	}
	u = 10
	if *p.Filter.User != 0 {
		t.Fatal("查詢範圍被呼叫端污染")
	}
	u = 0
	// A newly inserted row must not repeat or reorder the older ID page.
	if _, err := s.Audit(ctx, Event{At: at, Device: "phone", Kind: "force-stop", Package: f.Package, Result: f.Result}); err != nil {
		t.Fatal(err)
	}
	f.BeforeID = p.NextID
	next, err := s.QueryEvents(ctx, f)
	if err != nil || len(next.Events) != 1 || next.Events[0].ID != 1 || next.NextID != 0 {
		t.Fatalf("%+v %v", next, err)
	}
	f.BeforeID, f.Kind = 0, "' OR 1=1 --"
	p, err = s.QueryEvents(ctx, f)
	if err != nil || len(p.Events) != 0 {
		t.Fatal("篩選字串不能變為 SQL", err)
	}
	f.Device, f.User, f.Package, f.Kind, f.Result, f.Limit = "", nil, "", "", "", 100
	p, err = s.QueryEvents(ctx, f)
	if err != nil || len(p.Events) != 7 {
		t.Fatalf("全裝置：%+v %v", p, err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := s.QueryEvents(cancelled, f); err == nil {
		t.Fatal("忽略取消")
	}
	f.User = &u
	if _, err := s.QueryEvents(ctx, f); err == nil {
		t.Fatal("無裝置的使用者篩選應拒絕")
	}
	f.User, f.Limit = nil, 1001
	if _, err := s.QueryEvents(ctx, f); err == nil {
		t.Fatal("未限制頁面大小")
	}
}
