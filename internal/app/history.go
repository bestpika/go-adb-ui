package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/adb"
)

func historyRequest(packages, duration string) ([]string, time.Duration, error) {
	if duration == "" {
		duration = "24h"
	}
	d, err := time.ParseDuration(duration)
	if err != nil || d < time.Minute || d > 30*24*time.Hour {
		return nil, 0, fmt.Errorf("歷史範圍須為 1m 至 720h")
	}
	var result []string
	if strings.TrimSpace(packages) == "" {
		return []string{""}, d, nil
	}
	seen := map[string]bool{}
	for _, p := range strings.Split(packages, ",") {
		p = strings.TrimSpace(p)
		if !adb.Package(p) {
			return nil, 0, fmt.Errorf("比較套件名稱無效")
		}
		if !seen[p] {
			result = append(result, p)
			seen[p] = true
		}
	}
	if len(result) > 8 {
		return nil, 0, fmt.Errorf("最多比較 8 個 App")
	}
	return result, d, nil
}

func (a *Application) loadHistory(c Command) error {
	packages, duration, err := historyRequest(c.Package, c.Text)
	if err != nil {
		return err
	}
	a.mu.Lock()
	v := a.views[c.Serial]
	settings := a.settings
	a.mu.Unlock()
	if v.Identity.ID == "" {
		return fmt.Errorf("請先選取有身分資訊的監測裝置")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	to := time.Now()
	period := time.Duration(settings.AppSeconds) * time.Second
	if len(packages) == 1 && packages[0] == "" {
		period = time.Duration(settings.OverviewSeconds) * time.Second
	}
	plot, err := a.db.Compare(ctx, v.Identity.ID, v.Identity.User, packages, to.Add(-duration), to, 600, period)
	a.databaseFault(err)
	if err != nil {
		return fmt.Errorf("歷史查詢失敗：%w", err)
	}
	plot.Markers, err = a.historyMarkers(ctx, plot)
	if err != nil {
		plot.Markers = nil
		plot.MarkerError = "事件標記不可用：" + err.Error()
	}
	a.mu.Lock()
	a.historyPlot = plot
	a.history = nil
	a.mu.Unlock()
	return nil
}
