package app

import (
	"context"
	"fmt"
	"time"

	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/tooling"
)

func (a *Application) queryTool(kind string) error {
	if kind != "adb" {
		return fmt.Errorf("不支援的工具")
	}
	a.mu.Lock()
	if a.toolCancel != nil {
		a.mu.Unlock()
		return fmt.Errorf("已有工具查詢或下載中")
	}
	root, err := a.settings.ToolDirectory()
	if err != nil {
		a.mu.Unlock()
		return err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	a.toolCancel = cancel
	id, previous := playstore.NewID(), a.toolPathLocked(kind)
	a.toolConfirmation = nil
	a.toolDownload = &ToolDownload{ID: id, Kind: kind, Name: kind, Status: "running", Phase: "查詢 Google 官方最新穩定版"}
	a.wg.Add(1)
	resolve := a.toolResolver
	if resolve == nil {
		resolve = tooling.Latest
	}
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		defer cancel()
		s, err := resolve(ctx, kind)
		if err == nil {
			err = ctx.Err()
		}
		select {
		case a.toolResults <- toolResult{id: id, previous: previous, spec: &s, root: root, err: err}:
		case <-a.ctx.Done():
		}
	}()
	return nil
}
