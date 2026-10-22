package app

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/bestpika/go-adb-ui/internal/game"
	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/store"
)

func (a *Application) historyMarkers(ctx context.Context, p *store.Comparison) ([]store.ChartMarker, error) {
	var markers []store.ChartMarker
	add := func(m store.ChartMarker) error {
		if m.At.IsZero() || m.At.Before(p.From) || m.At.After(p.To) {
			return nil
		}
		if len(markers) >= 1000 {
			return fmt.Errorf("事件超過一千筆，請縮短歷史範圍；不顯示部分事件")
		}
		markers = append(markers, m)
		return nil
	}
	page, err := a.db.QueryEvents(ctx, store.EventFilter{Device: p.Device, User: &p.User, From: p.From, To: p.To, Limit: 1000})
	a.databaseFault(err)
	if err != nil {
		return nil, err
	}
	if page.NextID != 0 {
		return nil, fmt.Errorf("稽核事件超過一千筆，請縮短歷史範圍")
	}
	for _, e := range page.Events {
		if e.Kind != "force-stop" {
			continue
		}
		if err := add(store.ChartMarker{ID: fmt.Sprintf("audit/%d", e.ID), Source: "stop", At: e.At, Package: e.Package, Kind: e.Result, Detail: fmt.Sprintf("稽核 #%d；裝置 %s／使用者 %d／連線 %s。紀錄或終態時間，不等於手機精確停止時刻。\n%s", e.ID, e.Device, e.User, e.Session, e.Detail)}); err != nil {
			return nil, err
		}
	}
	games, err := (recoveryRecords{a}).ListRecords(ctx, "game_session", 10000)
	if err != nil {
		return nil, err
	}
	for key, raw := range games {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var s game.Session
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("遊戲歷史格式損毀：%w", err)
		}
		if s.Device != p.Device || s.User != p.User {
			continue
		}
		if s.ID != key || s.Connection == "" || s.Started.IsZero() {
			return nil, fmt.Errorf("遊戲歷史身分不足")
		}
		if err := add(store.ChartMarker{ID: "game/" + key + "/start", Source: "game", At: s.Started, Package: s.Package, Kind: "start", Detail: "本工具遊戲工作階段開始；不是手機 App 啟動或保活證據。連線：" + s.Connection}); err != nil {
			return nil, err
		}
		for i, m := range s.Markers {
			if err := add(store.ChartMarker{ID: fmt.Sprintf("game/%s/%d", key, i), Source: "game", At: m.At, Package: s.Package, Kind: m.Kind, Detail: m.Detail}); err != nil {
				return nil, err
			}
		}
		if !s.Ended.IsZero() {
			if err := add(store.ChartMarker{ID: "game/" + key + "/end", Source: "game", At: s.Ended, Package: s.Package, Kind: s.Status, Detail: "本工具工作階段結束或中斷，不代表手機 App 被停止。"}); err != nil {
				return nil, err
			}
		}
	}
	ops, err := (recoveryRecords{a}).ListRecords(ctx, "store-operation", 10000)
	if err != nil {
		return nil, err
	}
	for key, raw := range ops {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var op playstore.Operation
		if err := json.Unmarshal(raw, &op); err != nil {
			return nil, fmt.Errorf("商店歷史格式損毀：%w", err)
		}
		if op.Device != p.Device || op.User != p.User {
			continue
		}
		if op.ID != key || op.At.IsZero() {
			return nil, fmt.Errorf("商店歷史身分不足")
		}
		if err := add(store.ChartMarker{ID: "store/" + key, Source: "store", At: op.At, Package: op.Game, Kind: "operation", Detail: fmt.Sprintf("商店操作 %s；原值 %d；目前紀錄狀態 %s。標記時間僅為原始操作紀錄時間，不是停用／復原精確時間，不據此推定因果。\n%s", op.ID, op.Original, op.Status, op.Detail)}); err != nil {
			return nil, err
		}
	}
	sort.Slice(markers, func(i, j int) bool {
		if markers[i].At.Equal(markers[j].At) {
			return markers[i].ID < markers[j].ID
		}
		return markers[i].At.Before(markers[j].At)
	})
	return markers, nil
}
