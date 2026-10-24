package ui

import (
	"bytes"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/bestpika/go-adb-ui/internal/adb"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/device"
)

func parseInstalledMinKB(s string) (int64, bool, error) { return parseInstalledMinimum(s, "KB") }
func parseInstalledMinimum(s, unit string) (int64, bool, error) {
	mult := int64(1024)
	if unit == "MB" {
		mult *= 1024
	} else if unit != "KB" {
		return 0, true, fmt.Errorf("用量單位無效；修正前暫不顯示個別 App。")
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false, nil
	}
	invalid := fmt.Errorf("用量門檻須為非負整數，且不得超過 %d %s；修正前暫不顯示個別 App。", int64(math.MaxInt64)/mult, unit)
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, true, invalid
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n > math.MaxInt64/mult {
		return 0, true, invalid
	}
	return n * mult, true, nil
}

func (u *Window) homeRows() []layout.Widget {
	rows := []layout.Widget{u.actions(u.iconAction(&u.scan, iconRefresh, "偵測裝置", "僅列出 ADB 已知連線，不開始監測", true, false), u.iconAction(&u.addDevice, iconAdd, "新增裝置", "前往連線設定", false, false))}
	var cards []layout.Widget
	for _, v := range u.snapshot.Devices {
		if v.State == "disconnected" {
			continue
		}
		if u.deviceButtons[v.Serial] == nil {
			u.deviceButtons[v.Serial] = new(widget.Clickable)
		}
		cards = append(cards, u.card(u.choice(u.deviceButtons[v.Serial], statusParts(v.Model, v.Serial), false), u.note(statusLabel(v.State)), u.note(v.Error)))
	}
	for len(cards) > 0 {
		n := min(3, len(cards))
		rows = append(rows, u.columns(cards[:n]...))
		cards = cards[n:]
	}
	if len(rows) == 1 {
		rows = append(rows, u.connectionRows()...)
	}
	return rows
}

type installedEntry struct {
	pkg, name string
	rank      device.RankedApp
	measured  bool
}
type appRowActions struct {
	stop, toggle, more widget.Clickable
	connection         string
	disabled           bool
}

func (u *Window) installedEntries(v application.View) []installedEntry {
	ranks := map[string]device.RankedApp{}
	for _, g := range v.AppRanking {
		if g.Package != "" {
			ranks[g.Package] = g
		}
	}
	minimum, enabled, err := parseInstalledMinimum(u.installedMinKB.Text(), u.installedUnit.Text())
	if err != nil {
		return nil
	}
	query := strings.ToLower(strings.TrimSpace(u.installedSearch.Text()))
	var rows []installedEntry
	for _, p := range v.Installed {
		g, ok := ranks[p.Package]
		measured := ok && (g.Status == "valid" || g.Status == "partial")
		if u.memoryOnly.Value && (!measured || g.PSS <= 0) || enabled && (!measured || g.PSS < minimum) || u.runningOnly.Value && (!ok || len(g.Processes) == 0) {
			continue
		}
		system := v.SystemPackages[p.Package]
		if u.installedFilter == 1 && (v.SystemPackages == nil || system) || u.installedFilter == 2 && (v.SystemPackages == nil || !system) {
			continue
		}
		name := u.nameChoice(v, p.Package).Text
		if name == "" {
			name = p.Package
		}
		if query != "" && !strings.Contains(strings.ToLower(name+" "+p.Package), query) {
			continue
		}
		rows = append(rows, installedEntry{p.Package, name, g, measured})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if !u.rankByName.Value {
			if a.measured != b.measured {
				return a.measured
			}
			if a.rank.PSS != b.rank.PSS {
				if u.appSortAscending {
					return a.rank.PSS < b.rank.PSS
				}
				return a.rank.PSS > b.rank.PSS
			}
		}
		an, bn := strings.ToLower(a.name), strings.ToLower(b.name)
		if an != bn {
			if u.rankByName.Value && !u.appSortAscending {
				return an > bn
			}
			return an < bn
		}
		return a.pkg < b.pkg
	})
	return rows
}

// The ordinary-page fallback and the fixed desktop toolbar share the same controls.
func (u *Window) installedRows(v application.View) []layout.Widget {
	monitor, icon := "開始監測", iconObserve
	if v.Selected {
		monitor, icon = "停止監測", iconStop
	}
	rows := []layout.Widget{
		u.fields(u.pageTitle(), u.actions(u.iconAction(&u.monitorCurrent, icon, monitor, "唯讀 RAM 監測；不授權任何停止或停用", !v.Selected, false), u.iconAction(&u.rankingRefresh, iconRefresh, "更新用量", "更新記憶體用量", false, false), u.iconAction(&u.installedRefresh, iconRefresh, "更新清單", "核對已安裝 App", false, false), u.help("installed-apps", "顯示全部已安裝 App，預設 PSS 由大到小。點名稱或用量表頭切換排序。PSS 單位固定 MiB，不等於全機已用 RAM；部分用量保留品質標示。缺值不是 0，排序置底。篩選條件取交集；KB／MB 僅用於門檻輸入。名稱只解析可見項目的本機 APK，不上傳清單。停止與停用皆須另行確認，不需要先開始監測。"))),
		u.fieldToolbar(u.toolbarEditor(&u.installedSearch, "搜尋 App", "名稱或套件 ID", 208), u.toolbarEditor(&u.installedMinKB, "PSS 用量下限", "留白不限", 128), u.memoryUnitField, u.toolbarItem("", 0, u.tabChoice(&u.installedFilters[0], "全部 App", u.installedFilter == 0)), u.toolbarItem("", 0, u.tabChoice(&u.installedFilters[1], "非系統", u.installedFilter == 1)), u.toolbarItem("", 0, u.tabChoice(&u.installedFilters[2], "系統", u.installedFilter == 2)), u.toolbarCheck(&u.runningOnly, "僅執行中"), u.toolbarCheck(&u.memoryOnly, "僅有用量"), u.toolbarItem("", 0, u.button(&u.appFilterReset, "清除篩選"))),
	}
	if v.NameStatus != "" {
		rows = append(rows, u.note("名稱解析："+v.NamePackage+" · "+v.NameStatus))
	}
	for _, msg := range []string{v.InstalledError, v.ControlStateError, v.RankingError, v.Error} {
		if msg != "" {
			rows = append(rows, u.note(msg))
		}
	}
	if _, _, err := parseInstalledMinimum(u.installedMinKB.Text(), u.installedUnit.Text()); err != nil {
		rows = append(rows, u.note(err.Error()))
	}
	if v.BrowseStatus == "loading" {
		rows = append(rows, u.actions(u.note("正在核對清單與停用狀態…"), u.button(&u.installedCancel, "取消讀取")))
	}
	if v.BrowseStatus == "close-failed" {
		rows = append(rows, u.actions(u.button(&u.retryClose, "重試關閉"), u.button(&u.recoveryPage, "處理復原")))
	}
	if v.Error != "" {
		rows = append(rows, u.button(&u.reopenDevice, "重新開啟裝置"))
	}
	return rows
}

func (u *Window) installedFooter(v application.View) layout.Widget {
	var info []layout.Widget
	info = append(info, u.note(fmt.Sprintf("可用 RAM %s · 已安裝 %d 個 App · %s", memoryValue(v), len(v.Installed), freshness(time.Now(), v.RankingStarted, time.Duration(u.snapshot.Settings.RankingSeconds)*time.Second, v.Selected, v.RankingError == ""))))
	info = append(info, u.button(&u.importOpen, "匯入名稱與圖示"))
	if !v.InstalledAt.IsZero() {
		info = append(info, u.note("清單核對 "+v.InstalledAt.Local().Format("15:04:05")))
	}
	unattributed := 0
	for _, g := range v.AppRanking {
		if g.Package == "" {
			unattributed++
		}
	}
	if unattributed > 0 {
		info = append(info, u.button(&u.appUnattributed, fmt.Sprintf("查看未歸屬用量，%d 組", unattributed)))
	}
	return u.actions(info...)
}

func (u *Window) installedContent(gtx layout.Context) layout.Dimensions {
	v := u.current()
	rows := u.installedEntries(v)
	keys := make([]string, len(rows))
	for i, r := range rows {
		keys[i] = r.pkg
	}
	criteria := fmt.Sprintf("%s/%s/%s/%d/%t/%t/%t/%t", u.installedSearch.Text(), u.installedMinKB.Text(), u.installedUnit.Text(), u.installedFilter, u.runningOnly.Value, u.memoryOnly.Value, u.rankByName.Value, u.appSortAscending)
	if criteria != u.installedCriteria {
		u.installedTable.Vertical.First, u.installedTable.Vertical.Offset = 0, 0
	} else if i := u.installedTable.Vertical.First; i > 0 && i < len(u.installedRenderedKeys) {
		if next := slices.Index(keys, u.installedRenderedKeys[i]); next >= 0 {
			u.installedTable.Vertical.First = next
		}
	}
	u.installedCriteria, u.installedRenderedKeys = criteria, keys
	columns := []desktopColumn{{minWidth: 360, weight: 1}, {minWidth: 170}, {minWidth: 170}, {minWidth: 248}}
	return u.desktopContent(gtx, u.ordinaryRows(), &u.installedTable, len(rows), columns, func(gtx layout.Context, row, col int) layout.Dimensions {
		if row < 0 {
			name, pss := "App 名稱", "記憶體 PSS"
			arrow := " ↓"
			if u.appSortAscending {
				arrow = " ↑"
			}
			if u.rankByName.Value {
				name += arrow
			} else {
				pss += arrow
			}
			switch col {
			case 0:
				return u.shortButton(&u.appSortName, name, false)(gtx)
			case 1:
				return u.shortButton(&u.appSortMemory, pss, false)(gtx)
			default:
				return u.text([]string{"", "", "狀態", "操作"}[col])(gtx)
			}
		}
		r := rows[row]
		a := u.rowActions(v, r.pkg)
		switch col {
		case 0:
			return u.visibleName(v, r.pkg, u.appIdentity(v, r.pkg, r.name))(gtx)
		case 1:
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			value := "—"
			if r.measured {
				value = fmt.Sprintf("%.1f MiB", float64(r.rank.PSS)/(1024*1024))
			}
			l := material.Body1(u.theme, value)
			l.TextSize = 22
			l.Alignment = text.End
			l.MaxLines = 1
			return layout.E.Layout(gtx, l.Layout)
		case 2:
			state := "啟用狀態未核對"
			if v.DisabledPackages != nil {
				state = "已啟用"
				if a.disabled {
					state = "已停用"
				}
			}
			quality := "用量未取得"
			if r.measured {
				quality = statusLabel(r.rank.Status)
			}
			if r.rank.Status != "" && !r.measured {
				quality = statusLabel(r.rank.Status)
			}
			return u.stack(u.note(statusParts(appClassification(v, r.pkg), state)), u.note(quality))(gtx)
		default:
			return u.appRowControls(v, r.pkg, a)(gtx)
		}
	})
}

func (u *Window) rowActions(v application.View, pkg string) *appRowActions {
	if u.appActions == nil {
		u.appActions = map[string]*appRowActions{}
	}
	a := u.appActions[pkg]
	if a == nil {
		a = new(appRowActions)
		u.appActions[pkg] = a
	}
	a.connection, a.disabled = v.Connection, v.DisabledPackages[pkg]
	if u.copyPackages[pkg] == nil {
		u.copyPackages[pkg] = new(widget.Clickable)
		u.playLinks[pkg] = new(widget.Clickable)
	}
	if u.traceLinks[pkg] == nil {
		u.traceLinks[pkg] = new(widget.Clickable)
	}
	return a
}

func (u *Window) appIdentity(v application.View, pkg, name string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(32), gtx.Dp(32)))
				n := v.Names[pkg]
				key := v.Identity.Session + "/" + pkg + "/" + n.At.String()
				if im, ok := u.appIcons[key]; ok {
					return im.Layout(gtx)
				}
				if len(n.Icon) > 0 && len(n.Icon) <= 1<<20 {
					cfg, _, err := image.DecodeConfig(bytes.NewReader(n.Icon))
					if err == nil && cfg.Width == 64 && cfg.Height == 64 {
						if im, _, err := image.Decode(bytes.NewReader(n.Icon)); err == nil {
							if len(u.appIcons) >= 128 || u.appIcons == nil {
								u.appIcons = map[string]widget.Image{}
							}
							cached := widget.Image{Src: paint.NewImageOp(im), Fit: widget.Contain}
							u.appIcons[key] = cached
							return cached.Layout(gtx)
						}
					}
				}
				return iconPhone.Layout(gtx, u.theme.Palette.Fg)
			})
		}), layout.Flexed(1, u.stack(u.singleLine(name, 18), u.singleLine(pkg, 14))))
	}
}

func (u *Window) singleLine(s string, size float32) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := material.Body1(u.theme, s)
		l.TextSize = unit.Sp(size)
		l.MaxLines = 1
		if size < 16 {
			l.Color = u.colors().muted
		}
		return l.Layout(gtx)
	}
}

func (u *Window) appRowControls(v application.View, pkg string, a *appRowActions) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		toggle := "停用"
		if a.disabled {
			toggle = "恢復"
		}
		reason := appControlReason(v, pkg)
		anchor := image.Rect(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(16), gtx.Constraints.Max.X+gtx.Dp(8), gtx.Dp(56))
		return layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceEnd}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if v.Connection == "" || v.SystemPackages == nil || v.SystemPackages[pkg] {
					gtx = gtx.Disabled()
				}
				return u.shortButton(&a.stop, "停止", true)(gtx)
			}),
			layout.Rigid(layout.Spacer{Width: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if reason != "" {
					gtx = gtx.Disabled()
				}
				return u.shortButton(&a.toggle, toggle, false)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				u.recordPopupAnchor(&a.more, anchor)
				return u.iconButton(&a.more, iconMore, "其他功能與操作限制："+pkg+" "+reason)(gtx)
			}))
	}
}

func appClassification(v application.View, pkg string) string {
	if v.SystemPackages == nil || !slices.ContainsFunc(v.Installed, func(p device.Installed) bool { return p.Package == pkg }) {
		return "未知"
	}
	if v.SystemPackages[pkg] {
		return "系統"
	}
	return "一般"
}

func appControlReason(v application.View, pkg string) string {
	if v.Connection == "" || !v.Opened {
		return "請先連線核對裝置"
	}
	if v.SystemPackages == nil || v.DisabledPackages == nil {
		return "停用狀態或系統分類尚未核對，請更新清單"
	}
	if device.AppControlCritical(pkg) {
		return "核心套件不可變更；桌面、輸入法等其他限制會在確認前核對"
	}
	return ""
}

func (u *Window) updateInstalled(gtx layout.Context) {
	for _, c := range []struct {
		b    *widget.Clickable
		kind string
	}{{&u.monitorCurrent, "monitor"}, {&u.rankingRefresh, "refresh-ranking"}, {&u.retryClose, "prepare-tab-close"}, {&u.installedCancel, "cancel-installed"}, {&u.reopenDevice, "open-device"}, {&u.installedRefresh, "refresh-installed"}} {
		if c.b.Clicked(gtx) {
			u.send(application.Command{Kind: c.kind, Serial: u.selected})
		}
	}
	for i := range u.installedFilters {
		if u.installedFilters[i].Clicked(gtx) {
			u.installedFilter = i
		}
	}
	if u.appSortName.Clicked(gtx) {
		if u.rankByName.Value {
			u.appSortAscending = !u.appSortAscending
		} else {
			u.rankByName.Value = true
			u.appSortAscending = true
		}
	}
	if u.appSortMemory.Clicked(gtx) {
		if !u.rankByName.Value {
			u.appSortAscending = !u.appSortAscending
		} else {
			u.rankByName.Value = false
			u.appSortAscending = false
		}
	}
	if u.appFilterReset.Clicked(gtx) {
		u.installedSearch.SetText("")
		u.installedMinKB.SetText("")
		u.runningOnly.Value = false
		u.memoryOnly.Value = false
		u.installedFilter = 0
	}
	v := u.current()
	if u.appUnattributed.Clicked(gtx) {
		u.openAppDialog(v, "", &u.appUnattributed)
		return
	}
	for pkg, a := range u.appActions {
		stop, toggle, more := a.stop.Clicked(gtx), a.toggle.Clicked(gtx), a.more.Clicked(gtx)
		if !stop && !toggle && !more {
			continue
		}
		if u.page != appsPage || a.connection == "" || a.connection != v.Connection || !slices.ContainsFunc(v.Installed, func(p device.Installed) bool { return p.Package == pkg }) {
			u.localMessage = "裝置連線已變更，請重新選取 App"
			continue
		}
		if stop {
			if u.send(application.Command{Kind: "prepare-stop", Serial: v.Serial, Package: pkg}) {
				u.confirmationReturn = &a.stop
			}
			return
		}
		if toggle {
			if reason := appControlReason(v, pkg); reason != "" {
				u.localMessage = reason
				return
			}
			kind := "prepare-app-disable"
			if a.disabled {
				kind = "prepare-app-enable"
			}
			if u.send(application.Command{Kind: kind, Serial: v.Serial, Packages: []string{pkg}}) {
				u.confirmationReturn = &a.toggle
			}
			return
		}
		if more {
			u.openAppDialog(v, pkg, &a.more)
			return
		}
	}
	for pkg, b := range u.copyPackages {
		if b.Clicked(gtx) {
			gtx.Execute(clipboard.WriteCmd{Type: "application/text", Data: io.NopCloser(strings.NewReader(pkg))})
		}
	}
	for pkg, b := range u.playLinks {
		if b.Clicked(gtx) && adb.Package(pkg) {
			open := u.openPlay
			if open == nil {
				open = openPlayPackage
			}
			if err := open(pkg); err != nil {
				u.localMessage = "無法開啟瀏覽器：" + err.Error()
			}
		}
	}
}
