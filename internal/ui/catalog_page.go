package ui

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/component"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/catalog"
)

type aliasDialogState struct {
	open, adding, focusPending bool
	returnTo                   *widget.Clickable
	cancel                     widget.Clickable
	list                       widget.List
	options                    map[string]*widget.Clickable
	seen                       map[string]bool
	message                    string
	gesture                    doubleConfirm
}
type catalogRow struct {
	id, original, alias string
	pending             bool
}

func (u *Window) catalogDocument() catalog.Document {
	d, err := catalog.ImportAliases(u.snapshot.Features.Catalog, nil)
	if err != nil {
		return catalog.Document{Format: 2, Aliases: map[string]string{}, LegacyAliases: map[string][]string{}}
	}
	return d
}
func (u *Window) catalogEntries() []catalogRow {
	d := u.catalogDocument()
	m := map[string]catalogRow{}
	for id, value := range d.Aliases {
		if value != "" {
			m[id] = catalogRow{id: id, alias: value}
		}
	}
	for id, values := range d.LegacyAliases {
		if slices.ContainsFunc(values, func(v string) bool { return v != "" }) {
			m[id] = catalogRow{id: id, alias: "待確認：" + strings.Join(values, "／"), pending: true}
		}
	}
	for _, e := range d.Entries {
		if row, ok := m[e.ID]; ok && e.Name != "" {
			if row.original != "" {
				row.original += "\n"
			}
			row.original += localeLabel(e.Locale) + "：" + e.Name
			m[e.ID] = row
		}
	}
	needle := strings.ToLower(strings.TrimSpace(u.catalogSearch.Text()))
	rows := []catalogRow{}
	for _, row := range m {
		if row.original == "" {
			row.original = "尚未取得原名"
		}
		if needle == "" || strings.Contains(strings.ToLower(row.id+" "+row.original+" "+row.alias), needle) {
			rows = append(rows, row)
		}
	}
	slices.SortFunc(rows, func(a, b catalogRow) int { return strings.Compare(a.id, b.id) })
	return rows
}
func (u *Window) catalogRows() []layout.Widget {
	return append([]layout.Widget{
		u.helpLabel(u.pageTitle(), "name-catalog", "只列有自訂名稱或待決的 App，每 App ID 一列。所有手機共用唯一自訂名；原名保留，舊多值先選定。"),
		u.actionBar("catalog", []barAction{{button: &u.catalogAdd, icon: iconAdd, label: "新增自訂名稱", primary: true}}, []barAction{{button: &u.githubSync, icon: iconRefresh, label: "手動同步"}, {button: &u.configureGitHub, icon: iconWeb, label: "GitHub 同步設定"}}),
		u.bounded(500, u.editor(&u.catalogSearch, "搜尋自訂名稱", "App ID、原名或自訂名稱")), u.githubStatus(), u.text(u.snapshot.Features.CatalogError),
	}, u.nameImportRows()...)
}
func (u *Window) catalogContent(gtx layout.Context) layout.Dimensions {
	rows := u.catalogEntries()
	if u.catalogEdit == nil {
		u.catalogEdit = map[string]*widget.Clickable{}
	}
	for _, row := range rows {
		if u.catalogEdit[row.id] == nil {
			u.catalogEdit[row.id] = new(widget.Clickable)
		}
	}
	return layout.Inset{Top: 12, Bottom: 12, Left: 20, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		previous := u.anchorOrigin
		u.anchorOrigin = u.pageOrigin.Add(image.Pt(gtx.Dp(20), gtx.Dp(12)))
		defer func() { u.anchorOrigin = previous }()
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.stack(u.ordinaryRows()...)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if len(rows) == 0 {
					return u.text("沒有符合的自訂名稱；未設定自訂名稱的 App 不列出。")(gtx)
				}
				dim := func(axis layout.Axis, index, constraint int) int {
					if axis == layout.Vertical {
						if index == 0 {
							return gtx.Dp(44)
						}
						return gtx.Dp(72)
					}
					width := max(constraint, gtx.Dp(900))
					bounds := [...]int{0, 29, 58, 85, 100}
					return width*bounds[index+1]/100 - width*bounds[index]/100
				}
				cell := func(gtx layout.Context, row, col int) layout.Dimensions {
					defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
					paint.FillShape(gtx.Ops, u.colors().border, clip.Rect(image.Rect(0, gtx.Constraints.Max.Y-1, gtx.Constraints.Max.X, gtx.Constraints.Max.Y)).Op())
					return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if row < 0 {
							return u.text([]string{"App ID", "原名", "自訂名稱", "操作"}[col])(gtx)
						}
						r := rows[row]
						if col == 3 {
							return layout.W.Layout(gtx, u.button(u.catalogEdit[r.id], "編輯"))
						}
						label := material.Body1(u.theme, []string{r.id, r.original, r.alias}[col])
						label.MaxLines = 2
						return label.Layout(gtx)
					})
				}
				return component.Table(u.theme, &u.catalogTable).Layout(gtx, len(rows), 4, dim, func(gtx layout.Context, col int) layout.Dimensions { return cell(gtx, -1, col) }, cell)
			}))
	})
}
func (u *Window) openAliasDialog(id string, adding bool, from *widget.Clickable) {
	u.aliasDialog.gesture.reset()
	if from == nil {
		from = &u.catalogAdd
	}
	u.aliasDialog.open, u.aliasDialog.adding, u.aliasDialog.focusPending = true, adding, true
	u.aliasDialog.returnTo, u.aliasDialog.message = from, ""
	u.aliasDialog.options = map[string]*widget.Clickable{}
	u.aliasDialog.list.Axis, u.aliasDialog.list.Position = layout.Vertical, layout.Position{}
	u.catalogID.SetText(id)
	d := u.catalogDocument()
	u.catalogAlias.SetText(d.Aliases[id])
	for _, value := range d.LegacyAliases[id] {
		u.aliasDialog.options[value] = new(widget.Clickable)
	}
	u.modalReturnFocus = nil
}
func (u *Window) closeAliasDialog() {
	u.aliasDialog.open = false
	u.modalReturnFocus = u.aliasDialog.returnTo
}
func (u *Window) updateCatalog(gtx layout.Context) {
	if u.catalogAdd.Clicked(gtx) {
		u.openAliasDialog("", true, &u.catalogAdd)
		return
	}
	if u.saveAlias.Clicked(gtx) {
		u.openAliasDialog(u.packageEditor.Text(), false, &u.saveAlias)
		return
	}
	for id, b := range u.catalogEdit {
		if b.Clicked(gtx) {
			u.openAliasDialog(id, false, b)
			return
		}
	}
	if u.page == catalogPage {
		if u.aliasDialog.seen == nil {
			u.aliasDialog.seen = map[string]bool{}
		}
		for _, row := range u.catalogEntries() {
			if row.pending && !u.aliasDialog.seen[row.id] {
				u.aliasDialog.seen[row.id] = true
				u.openAliasDialog(row.id, false, u.catalogEdit[row.id])
				return
			}
		}
	}
}
func (u *Window) updateAliasDialog(gtx layout.Context) {
	for u.modalOutside.Clicked(gtx) {
	}
	for u.modalSurface.Clicked(gtx) {
	}
	if u.aliasDialog.cancel.Clicked(gtx) {
		u.closeAliasDialog()
		return
	}
	for value, b := range u.aliasDialog.options {
		if b.Clicked(gtx) {
			u.catalogAlias.SetText(value)
		}
	}
	u.aliasDialog.gesture.observe(u.catalogID.Text() + "\x00" + u.catalogAlias.Text())
	if u.catalogSave.Clicked(gtx) {
		id, value := strings.TrimSpace(u.catalogID.Text()), strings.TrimSpace(u.catalogAlias.Text())
		if _, err := catalog.SetAlias(u.catalogDocument(), id, value); err != nil {
			u.aliasDialog.message = err.Error()
			return
		}
		if u.aliasDialog.adding && value == "" {
			u.aliasDialog.message = "新增時請輸入自訂名稱"
			return
		}
		if !u.aliasDialog.gesture.accept(gtx.Now, u.catalogID.Text()+"\x00"+u.catalogAlias.Text()) {
			return
		}
		if u.send(application.Command{Kind: "catalog-alias", Package: id, Text: value}) {
			if u.page == catalogPage {
				// Saving can remove the row or exclude it from the current search.
				u.aliasDialog.returnTo = &u.catalogAdd
			}
			u.closeAliasDialog()
		}
	}
}
func (u *Window) aliasDialogPanel(gtx layout.Context) layout.Dimensions {
	if u.aliasDialog.focusPending {
		if gtx.Source.Focused(&u.aliasDialog.cancel) {
			u.aliasDialog.focusPending = false
		} else {
			gtx.Execute(key.FocusCmd{Tag: &u.aliasDialog.cancel})
		}
	}
	rows := []layout.Widget{u.note("同一 App 在所有手機共用一個自訂名稱；保存會取代舊值，留白清除但保留原名。")}
	if u.aliasDialog.adding {
		rows = append(rows, u.editor(&u.catalogID, "App ID", "org.example.app"))
	} else {
		rows = append(rows, u.text(u.catalogID.Text()))
	}
	d := u.catalogDocument()
	for _, e := range d.Entries {
		if e.ID == u.catalogID.Text() && e.Name != "" {
			rows = append(rows, u.text(localeLabel(e.Locale)+"原名："+e.Name))
		}
	}
	values := slices.Clone(d.LegacyAliases[u.catalogID.Text()])
	slices.Sort(values)
	if len(values) > 0 {
		rows = append(rows, u.text("舊名稱缺少可比較的修改時間，請選一個或自行輸入；確認前全部保留。"))
	}
	for _, value := range values {
		if u.aliasDialog.options[value] == nil {
			u.aliasDialog.options[value] = new(widget.Clickable)
		}
		label := value
		if label == "" {
			label = "清除自訂名稱"
		}
		rows = append(rows, u.button(u.aliasDialog.options[value], label))
	}
	rows = append(rows, u.editor(&u.catalogAlias, "自訂名稱", "留白清除"), u.text(u.aliasDialog.message))
	return u.dialogFrame(gtx, u.heading("編輯自訂名稱"), func(gtx layout.Context) layout.Dimensions {
		return material.List(u.theme, &u.aliasDialog.list).Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Bottom: 12}.Layout(gtx, rows[i])
		})
	}, u.actions(u.button(&u.aliasDialog.cancel, "取消"), u.bounded(190, u.button(&u.catalogSave, u.aliasDialog.gesture.label(gtx)))))
}
