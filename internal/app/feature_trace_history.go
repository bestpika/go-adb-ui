package app

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/bestpika/go-adb-ui/internal/adb"
	"github.com/bestpika/go-adb-ui/internal/external"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
	"slices"
	"strconv"
	"time"
)

func TraceHistoryKey(device string, user int) string {
	if device == "" {
		return "history:all"
	}
	return "history:" + device + "/" + strconv.Itoa(user)
}

func (a *Application) refreshTraceScopes(ctx context.Context) {
	if a.db == nil {
		return
	}
	scopes, e := a.db.LaunchScopes(ctx)
	if e == nil {
		a.mu.Lock()
		a.features.Scopes = scopes
		a.mu.Unlock()
	}
}
func (a *Application) queryTraceHistory(c Command) error {
	if c.Hours == 0 {
		c.Hours = 168
	}
	if c.Hours < 1 || c.Hours > 8760 || len(c.Text) > 512 {
		return fmt.Errorf("請指定 1 至 8760 小時與有效搜尋文字")
	}
	if len(c.Packages) > 10000 || !c.All && len(c.Packages) == 0 {
		return fmt.Errorf("請選擇歷史來源 App 或所有 App")
	}
	c.Packages = slices.Clone(c.Packages)
	slices.Sort(c.Packages)
	c.Packages = slices.Compact(c.Packages)
	for _, p := range c.Packages {
		if !adb.Package(p) && p != "android" {
			return fmt.Errorf("歷史來源套件無效")
		}
	}
	a.mu.Lock()
	v := a.views[c.Serial]
	db := a.db
	device, user := v.Identity.ID, v.Identity.User
	if c.Serial == "" {
		device, user = c.Device, c.User
	}
	key := TraceHistoryKey(device, user)
	if db == nil || c.Serial != "" && device == "" || user < 0 || a.closing != nil || a.rebuilding {
		a.mu.Unlock()
		return fmt.Errorf("請選擇可查詢的已保存裝置範圍")
	}
	q := store.LaunchQuery{Device: device, User: user, From: time.Now().Add(-time.Duration(c.Hours) * time.Hour).UnixMilli(), To: time.Now().UnixMilli(), Limit: 201, Text: c.Text}
	q.AllScopes = c.Serial == "" && device == ""
	if !c.All {
		q.Packages = slices.Clone(c.Packages)
	}
	if c.RequestID != "" {
		before, e := strconv.ParseInt(c.RequestID, 10, 64)
		old := a.features.Traces[key]
		if e != nil || before <= 0 || old.Before != before || old.Filter != c.Text || old.All != c.All || old.Hours != c.Hours || !slices.Equal(old.Packages, q.Packages) {
			a.mu.Unlock()
			return fmt.Errorf("查詢條件已變更，請重新查詢")
		}
		q.Before, q.From, q.To = before, old.From, old.To
	}
	id := playstore.NewID()
	tv := TraceView{Status: "loading", Detail: "正在查詢本機歷史", QueryID: id, Filter: c.Text, From: q.From, To: q.To, Hours: c.Hours, All: c.All, Packages: q.Packages}
	a.features.Traces[key] = tv
	a.wg.Add(1)
	a.mu.Unlock()
	a.publish()
	go func() {
		defer a.wg.Done()
		ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
		defer cancel()
		rows, e := db.QueryLaunches(ctx, q)
		tv.Status, tv.Detail = "history", "本機已保存歷史，依接收時段查詢，不讀手機 logcat"
		if e != nil {
			tv.Status, tv.Detail = "failed", "歷史讀取失敗"
		} else {
			if len(rows) > 200 {
				tv.More = true
				rows = rows[:200]
			}
			for _, r := range rows {
				var ev external.Event
				if json.Unmarshal(r.Payload, &ev) != nil {
					tv.Status, tv.Detail = "failed", "歷史紀錄格式無效"
					break
				}
				ev.RecordDevice, ev.RecordUser, ev.RecordID = r.Device, r.User, r.ID
				tv.Events = append(tv.Events, ev)
				tv.Before = r.ID
			}
		}
		a.mu.Lock()
		old := a.features.Traces[key]
		valid := old.QueryID == id && a.db == db && a.ctx.Err() == nil && a.closing == nil && !a.rebuilding
		if c.Serial != "" {
			current := a.views[c.Serial]
			valid = valid && current.Identity.ID == device && current.Identity.User == user
		}
		if valid {
			a.features.Traces[key] = tv
		}
		a.mu.Unlock()
		a.publish()
	}()
	return nil
}
