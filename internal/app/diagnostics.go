package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/game"
)

func (a *Application) observeGame(ctx context.Context, d *device.Android) {
	if a.games == nil || a.databaseFailed() {
		return
	}
	var active bool
	for _, g := range a.games.Snapshot() {
		if g.Device == d.Identity.ID && g.User == d.Identity.User && g.Current != nil && g.Current.Status == "active" && g.Current.Connection == d.Identity.Session {
			active = true
		}
	}
	if !active {
		return
	}
	query, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	at := time.Now()
	fg, e := d.Foreground(query)
	o := game.Observation{At: at, ForegroundChecked: true, ForegroundKnown: e == nil}
	if e == nil {
		for pkg := range fg {
			o.Foreground = append(o.Foreground, pkg)
		}
	}
	if ctx.Err() == nil {
		save, done := context.WithTimeout(ctx, 3*time.Second)
		defer done()
		a.databaseFault(a.games.Observe(save, d.Identity.ID, d.Identity.User, d.Identity.Session, o))
	}
}
func (a *Application) observeGameProcesses(ctx context.Context, d *device.Android, r device.AppReading) {
	if a.games == nil || a.databaseFailed() || !a.activeGame(d.Identity.ID, d.Identity.User, r.Package) {
		return
	}
	o := game.Observation{At: r.Started, ProcessesChecked: true, ProcessesKnown: r.Status == "valid" || r.Status == "not_running"}
	if r.Status == "valid" {
		for _, p := range r.Processes {
			o.Processes = append(o.Processes, p.Start)
		}
	}
	a.databaseFault(a.games.Observe(ctx, d.Identity.ID, d.Identity.User, d.Identity.Session, o))
}
func (a *Application) gameExits(c Command) error {
	d, parent, e := a.stopTarget(c.Serial)
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	var pkg string
	for _, g := range a.games.Snapshot() {
		if g.Device == d.Identity.ID && g.User == d.Identity.User && g.Current != nil && g.Current.Status == "active" && g.Current.Connection == d.Identity.Session {
			pkg = g.Current.Package
		}
	}
	if pkg == "" {
		return fmt.Errorf("請先開始遊戲工作階段")
	}
	r := d.ExitInfo(ctx, pkg)
	parts := []string{r.Status + "：" + r.Detail}
	for i, v := range r.Entries {
		if i >= 10 {
			break
		}
		parts = append(parts, fmt.Sprintf("裝置時間 %s／PID %d／%s／Android reason=%d %s", v.Timestamp, v.PID, v.Process, v.Reason, v.Label))
	}
	detail := strings.Join(parts, "\n")
	if len(detail) > 4000 {
		detail = strings.ToValidUTF8(detail[:4000], "")
	}
	e = a.games.Mark(ctx, d.Identity.ID, d.Identity.User, d.Identity.Session, "exit-reason", detail)
	a.databaseFault(e)
	return e
}
