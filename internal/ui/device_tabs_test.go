package ui

import (
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
	"github.com/bestpika/go-adb-ui/internal/playstore"
)

func TestDeviceTabsHomePlusAndIndependentDrafts(t *testing.T) {
	u := &Window{}
	u.initialize()
	s := &recordingActions{accept: true}
	u.Service = s
	if u.page != homePage || len(u.deviceTabs) != 0 || u.activeTab != "" {
		t.Fatal("啟動不是空首頁")
	}
	u.snapshot = layoutFixture().snapshot
	var r input.Router
	var ops op.Ops
	u.newTab.Click()
	frameLayout(u, &r, &ops, image.Pt(1200, 780), 1)
	if len(u.deviceTabs) != 0 || len(s.commands) != 0 {
		t.Fatal("＋不得建空白標籤或連線", s.commands)
	}
	u.openDeviceTab("fixture-usb-0")
	u.page = appsPage
	u.installedSearch.SetText("第一台搜尋")
	u.installedMinKB.SetText("1024")
	u.installedUnit.SetText("KB")
	u.memoryOnly.Value = true
	u.gamePackage.SetText("org.first.game")
	u.list.Position = layout.Position{First: 5}
	u.openDeviceTab("fixture-usb-3")
	u.page = 2
	u.packageEditor.SetText("org.second.app")
	if u.installedSearch.Text() != "" || u.gamePackage.Text() != "" || u.installedMinKB.Text() != "" || u.memoryOnly.Value || u.installedUnit.Text() != "MB" {
		t.Fatal("草稿跨裝置")
	}
	u.openDeviceTab("fixture-usb-0")
	if len(u.deviceTabs) != 2 || u.page != appsPage || u.installedSearch.Text() != "第一台搜尋" || u.gamePackage.Text() != "org.first.game" || u.list.Position.First != 5 || u.installedMinKB.Text() != "1024" || !u.memoryOnly.Value || u.installedUnit.Text() != "KB" {
		t.Fatal("切回遺失狀態")
	}
	u.showHome()
	u.toolsRoot.SetText("全域工具草稿")
	u.openDeviceTab("fixture-usb-3")
	u.showHome()
	if u.toolsRoot.Text() != "全域工具草稿" {
		t.Fatal("全域草稿遺失")
	}
	for _, c := range s.commands {
		if c.Kind != "open-device" && c.Kind != "cancel-name-visible" {
			t.Fatal("切換送出其他操作", c)
		}
	}
}

func TestInstalledCatalogHasNoHundredRowLimitAndFilters(t *testing.T) {
	u := layoutFixture()
	v := u.current()
	v.Opened = true
	v.InstalledAt = time.Now()
	v.SystemPackages = map[string]bool{}
	v.Installed = nil
	for i := 0; i < 160; i++ {
		pkg := fmt.Sprintf("org.example.app%03d", i)
		v.Installed = append(v.Installed, device.Installed{Package: pkg})
		if i < 5 {
			v.SystemPackages[pkg] = true
		}
	}
	u.installedFilter = 0
	all := u.installedEntries(v)
	u.installedFilter = 2
	system := u.installedEntries(v)
	if len(all) != 160 || len(system) != 5 {
		t.Fatal("清單遭截斷或分類錯誤", len(all), len(system))
	}
	u.installedFilter = 0
	u.installedSearch.SetText("app159")
	filtered := u.installedEntries(v)
	if len(all)-len(filtered) != 159 {
		t.Fatal("搜尋錯誤")
	}
	if len(u.visibleNames) != 0 {
		t.Fatal("僅建立 rows 不應傳輸 APK")
	}
	u.snapshot.Devices = []application.View{v}
	u.page = appsPage
	u.list.Position = layout.Position{}
	var r input.Router
	var ops op.Ops
	frameLayout(u, &r, &ops, image.Pt(1200, 780), 1)
	text := semanticText(r.AppendSemantics(nil))
	if !strings.Contains(text, "org.example.app159") || strings.Contains(text, "解除安裝") {
		t.Fatal(text)
	}
}

func TestRecoveryTargetIndependentOfActiveTab(t *testing.T) {
	u := layoutFixture()
	u.selected = u.snapshot.Devices[3].Serial
	u.snapshot.Pending = []playstore.Operation{{ID: "pending", Device: u.snapshot.Devices[0].Identity.ID, User: 0}}
	if got := u.recoverySerial("pending"); got != u.snapshot.Devices[0].Serial {
		t.Fatal(got)
	}
	if got := u.recoverySerial("unknown"); got != "" {
		t.Fatal("不能猜目前標籤", got)
	}
}

func TestClosedTransportAliasDoesNotRedirectNewTab(t *testing.T) {
	u := layoutFixture()
	u.snapshot.Devices[0].Opened = false
	u.snapshot.Devices[0].BrowseStatus = "closed"
	other := u.snapshot.Devices[3].Serial
	u.snapshot.Devices[3].AliasOf = u.snapshot.Devices[0].Serial
	u.openDeviceTab(other)
	u.syncTabs()
	if u.activeTab != other || u.deviceTabs[other] == nil {
		t.Fatal("舊別名不能把新連線導向已關閉標籤")
	}
}

func TestInstalledPlayOpensOnlyAfterExplicitClick(t *testing.T) {
	u := layoutFixture()
	v := u.current()
	calls := []string{}
	u.openPlay = func(pkg string) error { calls = append(calls, pkg); return nil }
	u.page = appsPage
	u.rowActions(v, v.Installed[0].Package)
	if len(calls) != 0 {
		t.Fatal("建立清單不得預先開啟 Play")
	}
	pkg := v.Installed[0].Package
	u.openAppDialog(v, pkg, &u.rowActions(v, pkg).more)
	u.appDialog.play.Click()
	var r input.Router
	var ops op.Ops
	frameLayout(u, &r, &ops, image.Pt(1200, 780), 1)
	if len(calls) != 1 || calls[0] != pkg {
		t.Fatal(calls)
	}
}
