package ui

import (
	"testing"

	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func TestRankDisclosureAndOnlyVerifiedTargets(t *testing.T) {
	u := Window{theme: material.NewTheme(), rankExpanded: "app/org.example.one"}
	v := application.View{AppRanking: []device.RankedApp{
		{Key: "app/org.example.one", Package: "org.example.one", Status: "valid", Processes: []device.AppProcess{{PID: 1, Start: "token"}}},
		{Key: "unknown/2", Status: "unknown"}, {Key: "uid/10000", Status: "shared_uid"}, {Key: "app/org.example.partial", Package: "org.example.partial", Status: "partial"},
	}}
	rows := u.rankingRows(v)
	if len(u.rankTargetButtons) != 1 || u.rankTargetButtons["org.example.one"] == nil {
		t.Fatal("未知或不完整群組不可提供套件入口")
	}
	u.rankExpanded = ""
	if len(u.rankingRows(v)) != len(rows)-2 {
		t.Fatal("明細未收合")
	}
	u.rankByName.Value = true
	u.rankingRows(v)
	u.rankingRows(application.View{})
	if len(u.rankButtons) != 0 || len(u.rankTargetButtons) != 0 {
		t.Fatal("按鈕未回收")
	}
}
