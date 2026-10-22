package ui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/store"
)

var seriesColors = []color.NRGBA{{R: 115, G: 100, B: 230, A: 255}, {R: 20, G: 170, B: 150, A: 255}, {R: 230, G: 135, B: 45, A: 255}, {R: 220, G: 80, B: 130, A: 255}, {R: 60, G: 150, B: 230, A: 255}, {R: 160, G: 140, B: 40, A: 255}, {R: 170, G: 90, B: 200, A: 255}, {R: 110, G: 160, B: 90, A: 255}}

func comparisonMax(p *store.Comparison) int64 {
	var max int64
	for _, s := range p.Series {
		for _, b := range s.Buckets {
			if b.Count > 0 && b.Max > max {
				max = b.Max
			}
		}
	}
	return max
}
func connected(a, b store.Bucket) bool {
	return a.Count > 0 && b.Count > 0 && !a.Break && !b.Break && a.Session == b.Session && b.Index == a.Index+1
}

func (u *Window) historyRows(current application.View) []layout.Widget {
	p := u.snapshot.HistoryPlot
	if p == nil {
		return nil
	}
	if p.Device != current.Identity.ID || p.User != current.Identity.User {
		return []layout.Widget{u.text("歷史查詢屬於其他裝置或使用者，請重新查詢；不顯示舊圖。")}
	}
	rows := []layout.Widget{u.text(fmt.Sprintf("歷史裝置 %s／使用者 %d｜%s 至 %s\n縱軸 0 至 %s；橫軸為上述完整時間。每格保留最小／最大值，空白、失敗與跨連線不連線；不是自動規則資料。", p.Device, p.User, p.From.Local().Format("01-02 15:04:05"), p.To.Local().Format("01-02 15:04:05"), mib(comparisonMax(p)))), u.comparisonChart(p)}
	for i, s := range p.Series {
		name := s.Package
		if name == "" {
			name = "裝置可用 RAM"
		}
		c := seriesColors[i%len(seriesColors)]
		label := fmt.Sprintf("● %s：%d 筆，其中 %d 筆缺值", name, s.Samples, s.Missing)
		rows = append(rows, func(gtx layout.Context) layout.Dimensions { l := materialLabel(u, label, c); return l(gtx) })
	}
	rows = append(rows, u.markerRows(p)...)
	return rows
}

func markerX(p *store.Comparison, m store.ChartMarker, width int) (int, bool) {
	if width < 5 || !p.To.After(p.From) || m.At.Before(p.From) || m.At.After(p.To) {
		return 0, false
	}
	return 2 + int(float64(m.At.Sub(p.From))/float64(p.To.Sub(p.From))*float64(width-4)), true
}

func markerColor(source string) color.NRGBA {
	switch source {
	case "stop":
		return color.NRGBA{R: 230, G: 90, B: 100, A: 180}
	case "store":
		return color.NRGBA{R: 230, G: 160, B: 30, A: 180}
	default:
		return color.NRGBA{R: 20, G: 160, B: 170, A: 180}
	}
}

func (u *Window) markerRows(p *store.Comparison) []layout.Widget {
	if p.MarkerError != "" {
		return []layout.Widget{u.text(p.MarkerError + "；記憶體曲線仍可用，不以沒有標記推論沒有事件。")}
	}
	rows := []layout.Widget{u.text(fmt.Sprintf("事件 %d 筆：紅線＝停止稽核，藍綠＝遊戲觀察／人工標記，橘線＝商店原始操作紀錄。包含同裝置／使用者其他 App 以供脈絡比較；重疊線可由下方逐筆查看。僅時間相關，不證明記憶體或廣告造成重啟。", len(p.Markers)))}
	if u.historyMarkerButtons == nil {
		u.historyMarkerButtons = map[string]*widget.Clickable{}
	}
	keep := map[string]bool{}
	for _, m := range p.Markers {
		keep[m.ID] = true
		if u.historyMarkerButtons[m.ID] == nil {
			u.historyMarkerButtons[m.ID] = &widget.Clickable{}
		}
		rows = append(rows, material.Button(u.theme, u.historyMarkerButtons[m.ID], fmt.Sprintf("%s｜%s／%s｜%s：展開／收合", m.At.Local().Format("01-02 15:04:05"), m.Source, m.Kind, m.Package)).Layout)
		if u.historyMarkerExpanded == m.ID {
			rows = append(rows, u.text(m.Detail))
		}
	}
	for id := range u.historyMarkerButtons {
		if !keep[id] {
			delete(u.historyMarkerButtons, id)
		}
	}
	return rows
}
func materialLabel(u *Window, text string, c color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		label := material.Body1(u.theme, text)
		label.Color = c
		return label.Layout(gtx)
	}
}
func (u *Window) comparisonChart(p *store.Comparison) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(220)))
		paint.FillShape(gtx.Ops, color.NRGBA{R: 128, G: 128, B: 128, A: 20}, clip.Rect{Max: size}.Op())
		max := comparisonMax(p)
		if max == 0 {
			max = 1
		}
		if p.Width < 1 {
			return layout.Dimensions{Size: size}
		}
		x := func(index int) float32 { return 2 + float32(index)*float32(size.X-4)/float32(p.Width) }
		y := func(v int64) float32 { return float32(size.Y-3) - float32(float64(v)/float64(max))*float32(size.Y-6) }
		for i, s := range p.Series {
			var path clip.Path
			path.Begin(gtx.Ops)
			for j, b := range s.Buckets {
				if b.Count == 0 {
					continue
				}
				path.MoveTo(f32.Pt(x(b.Index), y(b.Min)))
				path.LineTo(f32.Pt(x(b.Index), y(b.Max)+1))
				if j > 0 && connected(s.Buckets[j-1], b) {
					a := s.Buckets[j-1]
					path.MoveTo(f32.Pt(x(a.Index), y(a.Last)))
					path.LineTo(f32.Pt(x(b.Index), y(b.First)))
				}
			}
			paint.FillShape(gtx.Ops, seriesColors[i%len(seriesColors)], clip.Stroke{Path: path.End(), Width: 1.5}.Op())
		}
		for _, m := range p.Markers {
			if x, ok := markerX(p, m, size.X); ok {
				paint.FillShape(gtx.Ops, markerColor(m.Source), clip.Rect{Min: image.Pt(x, 1), Max: image.Pt(x+1, size.Y-1)}.Op())
			}
		}
		return layout.Dimensions{Size: size}
	}
}
