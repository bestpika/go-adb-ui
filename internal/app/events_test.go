package app

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func TestLoadEventsScopesAndFixedNextPage(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.mu.Lock()
	a.views["usb"] = View{Identity: device.Identity{ID: "phone", User: 0}}
	a.mu.Unlock()
	for i := 0; i < 102; i++ {
		if _, err := a.db.Audit(a.ctx, store.Event{At: time.Now(), Device: "phone", User: 0, Kind: "force-stop", Package: "org.example.app", Detail: "freshness=10s; sample=valid; allowlist=true"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.loadEvents(Command{}); err == nil {
		t.Fatal("不得預設查全部")
	}
	b, _ := json.Marshal(EventRequest{Duration: "24h", Package: "org.example.app", Kind: "force-stop"})
	if err := a.loadEvents(Command{Serial: "usb", Text: string(b)}); err != nil {
		t.Fatal(err)
	}
	if len(a.eventPage.Events) != 100 || a.eventPage.NextID == 0 || a.eventPage.Filter.Device != "phone" {
		t.Fatal("範圍或分頁錯誤")
	}
	to := a.eventPage.Filter.To
	if err := a.loadEvents(Command{Kind: "events-next", Serial: "other", Text: "not the old filter"}); err != nil {
		t.Fatal(err)
	}
	if len(a.eventPage.Events) != 2 || a.eventPage.Filter.To != to || a.eventPage.Filter.Device != "phone" {
		t.Fatal("下一頁應沿用固定範圍")
	}
	if err := a.loadEvents(Command{Kind: "events-next"}); err == nil {
		t.Fatal("不存在下一頁")
	}
	for _, text := range []string{`{"Duration":"721h"}`, `{"Package":"bad;rm"}`, `{"unknown":true}`, `{} {}`, `bad`} {
		if err := a.loadEvents(Command{Serial: "usb", Text: text}); err == nil {
			t.Fatal(text)
		}
	}
	if err := a.loadEvents(Command{Text: `{"All":true}`}); err != nil {
		t.Fatal(err)
	}
	if a.eventPage.Filter.Device != "" || a.eventPage.Filter.User != nil {
		t.Fatal("明確全部範圍")
	}
}
