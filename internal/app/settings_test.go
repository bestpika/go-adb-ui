package app

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/bestpika/go-adb-ui/internal/config"
)

func TestSettingsRevokeAndPersist(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ctx, cancel := context.WithCancel(a.ctx)
	defer cancel()
	a.workers["fake"] = worker{ctx: ctx, cancel: cancel, auto: newAutoRuntime()}
	a.views["fake"] = View{Selected: true}
	a.stopConfirmation = &StopConfirmation{Token: "old"}
	x := a.settings.Tuning()
	x.AppSeconds = 20
	x.Safety.CooldownSeconds = 7200
	b, _ := json.Marshal(x)
	if err := a.changeSettings(Command{Text: string(b)}); err == nil || ctx.Err() != nil {
		t.Fatal("no consent", err)
	}
	if err := a.changeSettings(Command{Text: string(b), Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	if ctx.Err() == nil || len(a.workers) != 0 || a.stopConfirmation != nil || a.views["fake"].Selected {
		t.Fatal("authorization survived")
	}
	saved, err := config.Load(filepath.Join(a.directory, "settings.json"))
	if err != nil || saved.AppSeconds != 20 || saved.AttemptWindow() != 2*time.Hour {
		t.Fatal(saved, err)
	}
	if err := a.changeSettings(Command{Text: `{"HistoryMiB":9223372036854775807}`, Confirmed: true}); err == nil || a.settings.AppSeconds != 20 {
		t.Fatal("invalid changed state", err)
	}
}

func TestSettingsRefuseActiveGame(t *testing.T) {
	a, err := Open(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	if err = a.games.Start(context.Background(), "fake", 0, "connection", "org.example.game"); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(a.settings.Tuning())
	if err = a.changeSettings(Command{Text: string(b), Confirmed: true}); err == nil {
		t.Fatal("active game interrupted")
	}
}
