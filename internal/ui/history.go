package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	application "github.com/bestpika/go-adb-ui/internal/app"
	"github.com/bestpika/go-adb-ui/internal/store"
)

var seriesColors = []color.NRGBA{{R: 115, G: 100, B: 230, A: 255}, {R: 20, G: 170, B: 150, A: 255}, {R: 230, G: 135, B: 45, A: 255}, {R: 220, G: 80, B: 130, A: 255}, {R: 60, G: 150, B: 230, A: 255}, {R: 160, G: 140, B: 40, A: 255}, {R: 170, G: 90, B: 200, A: 255}, {R: 110, G: 160, B: 90, A: 255}}

func (u *Window) seriesColor(i int) color.NRGBA {
	if u.snapshot.Settings.Dark {
		return seriesColors[i%len(seriesColors)]
	}
	colors := []color.NRGBA{rgb(99, 73, 196), rgb(14, 125, 112), rgb(168, 88, 0), rgb(183, 47, 107), rgb(24, 108, 183), rgb(125, 105, 0), rgb(142, 61, 176), rgb(75, 120, 52)}
	return colors[i%len(colors)]
}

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
		return []layout.Widget{u.text("裝置或使用者已變更，請重查歷史。")}
	}
	chartScope := fmt.Sprintf("%s/%d/%d/%d", p.Device, p.User, p.From.UnixNano(), p.To.UnixNano())
	if chartScope != u.chartScope {
		u.chartScope = chartScope
		u.chartSelected = false
		u.hiddenSeries = map[string]bool{}
		u.legendButtons = map[string]*widget.Clickable{}
	}
	if u.hiddenSeries == nil {
		u.hiddenSeries = map[string]bool{}
	}
	if u.legendButtons == nil {
		u.legendButtons = map[string]*widget.Clickable{}
	}
	rows := []layout.Widget{u.helpRow("history-loaded", fmt.Sprintf("已載入：%s／使用者 %d · %s ～ %s", p.Device, p.User, p.From.Local().Format("01-02 15:04:05"), p.To.Local().Format("01-02 15:04:05")), "圖表保留區間最小／最大值；缺值與跨連線不連線，不作規則依據。"), u.card(u.comparisonChart(p), func(gtx layout.Context) layout.Dimensions {
		return u.helpRow("history-chart", u.chartReading(p), "滑鼠或左右鍵選取；Home／End 跳至起訖。區間為降採樣，不等於原始單筆時間。")(gtx)
	})}
	for i, s := range p.Series {
		name := s.Package
		if name == "" {
			name = "裝置可用 RAM"
		}
		if u.legendButtons[s.Package] == nil {
			u.legendButtons[s.Package] = &widget.Clickable{}
		}
		label := fmt.Sprintf("曲線 %d · %s：%d 筆，缺值 %d", i+1, name, s.Samples, s.Missing)
		if u.hiddenSeries[s.Package] {
			label += " · 已隱藏"
		} else {
			label += " · 顯示中"
		}
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					paint.FillShape(gtx.Ops, u.seriesColor(i), clip.Rect{Min: image.Pt(0, gtx.Dp(10)), Max: image.Pt(gtx.Dp(20), gtx.Dp(14))}.Op())
					return layout.Dimensions{Size: image.Pt(gtx.Dp(28), gtx.Dp(24))}
				}),
				layout.Flexed(1, u.choice(u.legendButtons[s.Package], label, !u.hiddenSeries[s.Package])))
		})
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
		return []layout.Widget{u.text(p.MarkerError + "；曲線可用，事件標記不完整。")}
	}
	rows := []layout.Widget{u.helpRow("history-markers", fmt.Sprintf("事件 %d 筆 · 紅：停止／藍綠：遊戲／橘：商店", len(p.Markers)), "含同裝置與使用者的其他 App；逐筆可看重疊事件，時間相關不等於重啟原因。")}
	if u.historyMarkerButtons == nil {
		u.historyMarkerButtons = map[string]*widget.Clickable{}
	}
	keep := map[string]bool{}
	for _, m := range p.Markers {
		keep[m.ID] = true
		if u.historyMarkerButtons[m.ID] == nil {
			u.historyMarkerButtons[m.ID] = &widget.Clickable{}
		}
		rows = append(rows, u.fields(u.text(fmt.Sprintf("%s｜%s／%s｜%s", m.At.Local().Format("01-02 15:04:05"), m.Source, m.Kind, m.Package)), u.button(u.historyMarkerButtons[m.ID], "事件完整內容")))
	}
	for id := range u.historyMarkerButtons {
		if !keep[id] {
			delete(u.historyMarkerButtons, id)
		}
	}
	return rows
}
func (u *Window) comparisonChart(p *store.Comparison) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(unit.Dp(252)))
		left, top, bottom := gtx.Dp(76), gtx.Dp(12), size.Y-gtx.Dp(28)
		width := size.X - left - gtx.Dp(12)
		if width < 8 || p.Width < 1 {
			return layout.Dimensions{Size: size}
		}
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &u.chartInput, Kinds: pointer.Move})
			if !ok {
				break
			}
			e := ev.(pointer.Event)
			u.chartIndex = chartBucket(float64(e.Position.X)-float64(left), width, p.Width)
			u.chartSelected = true
		}
		for {
			ev, ok := gtx.Event(key.Filter{Focus: &u.chartInput, Name: key.NameLeftArrow}, key.Filter{Focus: &u.chartInput, Name: key.NameRightArrow}, key.Filter{Focus: &u.chartInput, Name: key.NameHome}, key.Filter{Focus: &u.chartInput, Name: key.NameEnd})
			if !ok {
				break
			}
			e := ev.(key.Event)
			if e.State != key.Press {
				continue
			}
			switch e.Name {
			case key.NameLeftArrow:
				u.chartIndex--
			case key.NameRightArrow:
				u.chartIndex++
			case key.NameHome:
				u.chartIndex = 0
			case key.NameEnd:
				u.chartIndex = p.Width - 1
			}
			u.chartIndex = maxInt(0, minInt(p.Width-1, u.chartIndex))
			u.chartSelected = true
		}
		if u.chartInput.Clicked(gtx) {
			u.chartSelected = true
		}
		return u.chartInput.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
			pointer.CursorCrosshair.Add(gtx.Ops)
			if gtx.Focused(&u.chartInput) {
				paint.FillShape(gtx.Ops, u.colors().border, clip.Stroke{Path: clip.Rect{Max: size}.Path(), Width: 2}.Op())
			}
			max := comparisonMax(p)
			if max == 0 {
				max = 1
			}
			x := func(index int) float32 { return float32(left) + float32(index)*float32(width)/float32(p.Width) }
			y := func(v int64) float32 { return float32(bottom) - float32(float64(v)/float64(max))*float32(bottom-top) }
			for i := 0; i <= 4; i++ {
				v := max * int64(4-i) / 4
				py := int(y(v))
				paint.FillShape(gtx.Ops, u.colors().border, clip.Rect{Min: image.Pt(left, py), Max: image.Pt(left+width, py+1)}.Op())
				offset := op.Offset(image.Pt(0, maxInt(0, py-gtx.Dp(7)))).Push(gtx.Ops)
				labelgtx := gtx
				labelgtx.Constraints = layout.Constraints{Max: image.Pt(left-gtx.Dp(8), gtx.Dp(24))}
				u.note(fmt.Sprintf("%.0f MiB", float64(v)/(1<<20)))(labelgtx)
				offset.Pop()
			}
			for i := 0; i < 3; i++ {
				at := p.From.Add(time.Duration(i) * p.To.Sub(p.From) / 2)
				px := left + i*width/2
				if i == 2 {
					px -= gtx.Dp(42)
				}
				offset := op.Offset(image.Pt(px, bottom+gtx.Dp(6))).Push(gtx.Ops)
				labelgtx := gtx
				labelgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(64), gtx.Dp(20))}
				u.note(at.Local().Format("15:04"))(labelgtx)
				offset.Pop()
			}
			for i, s := range p.Series {
				if u.hiddenSeries[s.Package] {
					continue
				}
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
				paint.FillShape(gtx.Ops, u.seriesColor(i), clip.Stroke{Path: path.End(), Width: float32(gtx.Dp(2))}.Op())
			}
			for _, m := range p.Markers {
				if x, ok := markerX(p, m, width); ok {
					paint.FillShape(gtx.Ops, markerColor(m.Source), clip.Rect{Min: image.Pt(left+x, top), Max: image.Pt(left+x+1, bottom)}.Op())
				}
			}
			if u.chartSelected {
				px := int(x(maxInt(0, minInt(p.Width-1, u.chartIndex))))
				paint.FillShape(gtx.Ops, u.theme.Palette.Fg, clip.Rect{Min: image.Pt(px, top), Max: image.Pt(px+1, bottom)}.Op())
			}
			return layout.Dimensions{Size: size}
		})
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
func chartBucket(x float64, width, buckets int) int {
	if width <= 0 || buckets <= 0 {
		return 0
	}
	return maxInt(0, minInt(buckets-1, int(x/float64(width)*float64(buckets))))
}

func (u *Window) chartReading(p *store.Comparison) string {
	if !u.chartSelected || p.Width < 1 {
		return "指向或聚焦圖表查看區間。"
	}
	index := maxInt(0, minInt(p.Width-1, u.chartIndex))
	from := p.From.Add(time.Duration(float64(p.To.Sub(p.From)) * float64(index) / float64(p.Width)))
	to := p.From.Add(time.Duration(float64(p.To.Sub(p.From)) * float64(index+1) / float64(p.Width)))
	lines := []string{fmt.Sprintf("區間 %s 至 %s", from.Local().Format("01-02 15:04:05"), to.Local().Format("15:04:05"))}
	for i, s := range p.Series {
		if u.hiddenSeries[s.Package] {
			continue
		}
		name := s.Package
		if name == "" {
			name = "裝置可用 RAM"
		}
		value := "缺值／無樣本，不補零"
		for _, b := range s.Buckets {
			if b.Index == index {
				if b.Count > 0 {
					value = fmt.Sprintf("%s～%s · 有效 %d 筆／缺值 %d", mib(b.Min), mib(b.Max), b.Count, b.Missing)
					if b.Break {
						value += " · 有缺口或跨連線，不連線"
					}
				}
				break
			}
		}
		lines = append(lines, fmt.Sprintf("曲線 %d · %s：%s", i+1, name, value))
	}
	return strings.Join(lines, "\n")
}
