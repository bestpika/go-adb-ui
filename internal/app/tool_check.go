package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/bestpika/go-adb-ui/internal/playstore"
	"github.com/bestpika/go-adb-ui/internal/tooling"
)

type ToolCheck struct {
	ID, Path, Status, Version, Detail string
	At                                time.Time
}

func probeTool(ctx context.Context, path, kind string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("請輸入工具完整路徑")
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return "", fmt.Errorf("路徑沒有工具檔案")
	}
	if err != nil {
		return "", fmt.Errorf("無法讀取工具檔案：%w", err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("路徑不是一般工具檔案")
	}
	version, _, err := tooling.Version(ctx, path, kind, nil)
	return version, err
}

func (a *Application) checkTool(kind, path string) error {
	if kind != "adb" {
		return fmt.Errorf("不支援的工具")
	}
	a.mu.Lock()
	if a.closing != nil || a.ctx.Err() != nil || a.toolChecks[kind].Status == "running" {
		a.mu.Unlock()
		return fmt.Errorf("工具正在偵測或程式正在關閉")
	}
	if a.toolChecks == nil {
		a.toolChecks = map[string]ToolCheck{}
	}
	id := playstore.NewID()
	a.toolChecks[kind] = ToolCheck{ID: id, Path: path, Status: "running", Detail: "正在檢查檔案及版本，不保存或切換工具"}
	probe := a.toolProbe
	if probe == nil {
		probe = probeTool
	}
	ctx, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	a.wg.Add(1)
	a.mu.Unlock()
	go func() {
		defer a.wg.Done()
		defer cancel()
		version, err := probe(ctx, path, kind)
		if err == nil {
			err = ctx.Err()
		}
		check := ToolCheck{ID: id, Path: path, At: time.Now(), Status: "ready", Version: version, Detail: "工具存在且版本查詢成功；未保存或切換設定"}
		if err != nil {
			check.Status, check.Detail, check.Version = "failed", safeError(err), ""
		}
		a.mu.Lock()
		if a.toolChecks[kind].ID == id {
			if a.closing != nil || a.ctx.Err() != nil {
				check.Status, check.Version, check.Detail = "canceled", "", "偵測已結束；請返回後重新偵測"
			}
			a.toolChecks[kind] = check
		}
		a.mu.Unlock()
		a.publish()
	}()
	return nil
}
