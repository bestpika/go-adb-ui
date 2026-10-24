package ui

import (
	"gioui.org/io/input"
	"testing"

	"gioui.org/layout"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func TestVisibleNamesNeverRequestNetworkWhenLaidOut(t *testing.T) {
	s, err := application.Open(t.TempDir(), true)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	u := Window{Service: s}
	v := application.View{Serial: "fake", Selected: true, Identity: device.Identity{Session: "session"}}
	laidOut := 0
	row := u.visibleName(v, "org.test", func(layout.Context) layout.Dimensions { laidOut++; return layout.Dimensions{} })
	if len(u.visibleNames) != 0 {
		t.Fatal("off-screen row triggered lookup")
	}
	var router input.Router
	gtx := layout.Context{Source: router.Source()}
	row(gtx)
	row(gtx)
	if laidOut != 2 || len(u.visibleNames) != 0 {
		t.Fatal(laidOut, u.visibleNames)
	}
	for _, modify := range []func(){
		func() { v.Selected = false },
		func() { v.Selected = true; u.snapshot.DatabaseError = "rescue" },
		func() { u.snapshot.DatabaseError = ""; u.snapshot.Closing = &application.ClosingState{} },
	} {
		modify()
		u.visibleName(v, "org.other", func(layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
		if len(u.visibleNames) != 0 {
			t.Fatal("inactive/rescue/closing view requested name")
		}
	}
}
