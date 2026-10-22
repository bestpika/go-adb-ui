package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/store"
)

type EventRequest struct {
	All                             bool
	Duration, Package, Kind, Result string
}

func (a *Application) loadEvents(c Command) error {
	var f store.EventFilter
	if c.Kind == "events-next" {
		a.mu.Lock()
		if a.eventPage == nil || a.eventPage.NextID == 0 {
			a.mu.Unlock()
			return fmt.Errorf("沒有下一頁稽核事件")
		}
		f = a.eventPage.Filter
		f.BeforeID = a.eventPage.NextID
		a.mu.Unlock()
	} else {
		var r EventRequest
		if len(c.Text) > 2048 {
			return fmt.Errorf("稽核篩選內容過長")
		}
		if c.Text != "" {
			d := json.NewDecoder(strings.NewReader(c.Text))
			d.DisallowUnknownFields()
			if err := d.Decode(&r); err != nil {
				return fmt.Errorf("稽核篩選格式錯誤：%w", err)
			}
			if err := d.Decode(new(any)); err != io.EOF {
				return fmt.Errorf("稽核篩選不可包含額外內容")
			}
		}
		_, duration, err := historyRequest("", r.Duration)
		if err != nil {
			return err
		}
		if r.Package != "" && !adb.Package(r.Package) {
			return fmt.Errorf("稽核套件名稱無效")
		}
		now := time.Now()
		f = store.EventFilter{From: now.Add(-duration), To: now, Limit: 100, Package: r.Package, Kind: r.Kind, Result: r.Result}
		if !r.All {
			a.mu.Lock()
			v := a.views[c.Serial]
			a.mu.Unlock()
			if v.Identity.ID == "" {
				return fmt.Errorf("請選取有身分資訊的裝置，或明確勾選全部裝置／使用者")
			}
			u := v.Identity.User
			f.Device, f.User = v.Identity.ID, &u
		}
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Second)
	defer cancel()
	page, err := a.db.QueryEvents(ctx, f)
	a.databaseFault(err)
	if err != nil {
		return fmt.Errorf("稽核查詢失敗：%w", err)
	}
	a.mu.Lock()
	a.eventPage, a.events = page, page.Events
	a.mu.Unlock()
	return nil
}
