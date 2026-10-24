package ui

import (
	"strings"
	"testing"
	"time"

	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/config"
)

func TestCapabilitiesDoNotInventSupport(t *testing.T) {
	s := application.Snapshot{Settings: config.Default()}
	if len(capabilityLines(application.View{}, time.Now(), s)) != 0 {
		t.Fatal("沒有手機不應產生空白診斷")
	}
	text := strings.Join(capabilityLines(application.View{Serial: "fixture", State: "device"}, time.Now(), s), "\n")
	for _, want := range []string{"尚無可靠值", "尚未查詢", "尚無"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %s: %s", want, text)
		}
	}
	u := Window{theme: material.NewTheme(), snapshot: s}
	u.initialize()
	for tab := 5; tab < 9; tab++ {
		u.page = tab
		if len(u.rows()) < 2 {
			t.Fatalf("missing tab %d", tab)
		}
	}
}
