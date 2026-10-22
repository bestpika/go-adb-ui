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
	text := strings.Join(capabilityLines(application.View{}, time.Now(), s), "\n")
	for _, want := range []string{"尚無可靠值", "尚未查詢", "未探測不宣稱支援", "尚無"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %s: %s", want, text)
		}
	}
	u := Window{theme: material.NewTheme(), page: 5, snapshot: s}
	for tab := 0; tab < 3; tab++ {
		u.settingsTab = tab
		if len(u.rows()) < 2 {
			t.Fatalf("missing tab %d", tab)
		}
	}
}
