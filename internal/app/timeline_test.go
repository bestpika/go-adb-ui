package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/game"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func TestHistoryMarkersScopeSourcesAndOriginalTimes(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	now := time.Now().Truncate(time.Millisecond)
	p := &store.Comparison{Device: "phone", User: 0, From: now.Add(-time.Hour), To: now}
	detail := strings.Repeat("完整決策證據", 500)
	for _, e := range []store.Event{
		{Device: "phone", User: 0, At: now.Add(-time.Minute), Kind: "force-stop", Result: "unknown", Detail: detail},
		{Device: "phone", User: 10, At: now.Add(-time.Minute), Kind: "force-stop"},
		{Device: "other", User: 0, At: now.Add(-time.Minute), Kind: "force-stop"},
		{Device: "phone", User: 0, At: now.Add(-2 * time.Hour), Kind: "force-stop"},
	} {
		if _, err := a.db.Audit(a.ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	s := game.Session{ID: "game", Device: "phone", User: 0, Connection: "connection", Package: "org.example.game", Started: now.Add(-30 * time.Minute), Ended: now.Add(-10 * time.Minute), Status: "ended", Markers: []game.Marker{{At: now.Add(-20 * time.Minute), Kind: "reward-failed", Detail: "人工回報"}}}
	if err := a.db.Put(a.ctx, "game_session", s.ID, s); err != nil {
		t.Fatal(err)
	}
	op := playstore.Operation{ID: "operation", Device: "phone", Session: "connection", Install: "fixture-install", User: 0, Game: s.Package, At: now.Add(-25 * time.Minute), Status: "restored", Original: 0}
	if err := a.db.Put(a.ctx, "store-operation", op.ID, op); err != nil {
		t.Fatal(err)
	}
	got, err := a.historyMarkers(a.ctx, p)
	if err != nil || len(got) != 5 {
		t.Fatal(got, err)
	}
	for i, m := range got {
		if i > 0 && m.At.Before(got[i-1].At) {
			t.Fatal("排序")
		}
		if m.Source == "store" && (!m.At.Equal(op.At) || !strings.Contains(m.Detail, "不是停用／復原精確時間")) {
			t.Fatal(m)
		}
		if m.Source == "stop" && !strings.Contains(m.Detail, detail) {
			t.Fatal("截斷原因")
		}
	}
	a.mu.Lock()
	a.views["usb"] = View{Identity: device.Identity{ID: "phone", User: 0}}
	a.mu.Unlock()
	if err := a.loadHistory(Command{Serial: "usb", Text: "1h"}); err != nil {
		t.Fatal(err)
	}
	if len(a.historyPlot.Markers) != 5 || a.historyPlot.MarkerError != "" {
		t.Fatal("未整合")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	cancel()
	if _, err := a.historyMarkers(ctx, p); err == nil {
		t.Fatal("取消未生效")
	}
}

func TestHistoryMarkersLimitAndFailureDoNotHideCurve(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	now := time.Now()
	s := game.Session{ID: "many", Device: "phone", Connection: "connection", Started: now.Add(-time.Minute)}
	for i := 0; i < 1001; i++ {
		s.Markers = append(s.Markers, game.Marker{At: now.Add(-time.Second), Kind: "ad"})
	}
	if err := a.db.Put(a.ctx, "game_session", s.ID, s); err != nil {
		t.Fatal(err)
	}
	p := &store.Comparison{Device: "phone", From: now.Add(-time.Hour), To: now}
	if markers, err := a.historyMarkers(a.ctx, p); err == nil || len(markers) != 0 {
		t.Fatal("不可靜默顯示部分事件")
	}
	a.mu.Lock()
	a.views["usb"] = View{Identity: device.Identity{ID: "phone"}}
	a.mu.Unlock()
	if err := a.loadHistory(Command{Serial: "usb", Text: "1h"}); err != nil {
		t.Fatal(err)
	}
	if a.historyPlot == nil || len(a.historyPlot.Markers) != 0 || a.historyPlot.MarkerError == "" {
		t.Fatal("曲線不可用或事件錯誤隱藏")
	}
}
