package workspace

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

const monitorPlotHeight = 24

func monitorGradient(c *ui.Context, ink ui.Color) ui.LinearGradient {
	return ui.LinearGradient{From: ink, To: ink.Mix(c.Theme().Text, .32), Angle: 90}
}

// Keep the summary and detail charts on the same elapsed-time axis. Missing
// readings break a line, and a single reading is a point, not a flat trend.
func monitorSpark(c *ui.Context, points []monitorPoint, ink ui.Color, peak float64, value func(monitorPoint) float64, format func(float64) string) {
	area := ui.Box(c).FillWidth().Height(monitorPlotHeight).Description("最近五分钟")
	drawMonitorLine(c, area, points, ink, peak, value, format, false)
}

func drawMonitorLine(c *ui.Context, area ui.Element, points []monitorPoint, ink ui.Color, peak float64, value func(monitorPoint) float64, format func(float64) string, grid bool) string {
	var inspected string
	if len(points) == 0 {
		return ""
	}
	start := points[len(points)-1].at.Add(-monitorHistoryWindow)
	xs := make([]float32, len(points))
	for i, p := range points {
		xs[i] = float32(p.at.Sub(start)) / float32(monitorHistoryWindow)
	}
	selected := ui.Local(area, "point", func() int { return -1 })
	describe := func(i int) string { return points[i].at.Format("15:04:05") + " · " + format(value(points[i])) }
	chart.Select(c, area, selected, xs, describe)
	index := *selected
	if index >= 0 {
		inspected = format(value(points[index]))
		area.Tooltip(describe(index))
	}
	rule, cursor := c.Theme().Border, c.Theme().TextMuted
	stroke := monitorGradient(c, ink)
	fade := ui.LinearGradient{From: ink.Alpha(.24), To: ink.Alpha(0), Angle: 180}
	area.Draw(func(p *ui.Painter, r ui.Rect) {
		r.X, r.Y, r.W, r.H = r.X+2, r.Y+2, max(0, r.W-4), max(0, r.H-4)
		if grid {
			for _, level := range []float32{0, .5, 1} {
				y := chart.Y(r, level)
				p.Line(r.X, y, r.X+r.W, y, 1, rule)
			}
		}
		if index >= 0 {
			x := chart.X(r, xs[index])
			p.Line(x, r.Y, x, r.Y+r.H, 1, cursor)
		}
		var line, fill ui.Path
		var firstX, lastX, lastY float32
		var marker ui.Rect
		// Close each continuous run at the baseline, never across missing samples.
		count := 0
		flush := func() {
			if count == 1 {
				p.Fill(ui.Rect{X: lastX - 1.5, Y: lastY - 1.5, W: 3, H: 3}, ink, 1.5)
			} else if count > 1 {
				fill.LineTo(lastX, r.Y+r.H).LineTo(firstX, r.Y+r.H).Close()
				p.FillPathGradient(&fill, fade)
				p.StrokePathGradient(&line, 2, stroke)
			}
			count = 0
		}
		for i, point := range points {
			v := value(point)
			if !(v >= 0 && v <= peak) || xs[i] < 0 {
				flush()
				continue
			}
			if count > 0 && point.at.Sub(points[i-1].at) > 3*monitorInterval {
				flush()
			}
			x, y := chart.X(r, xs[i]), chart.Y(r, float32(v/peak))
			if count == 0 {
				firstX = x
				line.Reset().MoveTo(x, y)
				fill.Reset().MoveTo(x, y)
			} else {
				line.LineTo(x, y)
				fill.LineTo(x, y)
			}
			count++
			lastX, lastY = x, y
			if i == index {
				marker = ui.Rect{X: x - 3, Y: y - 3, W: 6, H: 6}
			}
		}
		flush()
		if marker.W > 0 {
			p.Fill(marker, ink, 3)
		}
	})
	return inspected
}

func monitorSegments(c *ui.Context, percent float64, ink ui.Color) {
	const count = 18
	track := c.Theme().Border
	blue := monitorColors(c).disk
	ui.Box(c).Height(monitorPlotHeight).FillWidth().Label("CPU 使用率").Tooltip(monitorPercent(percent)).Draw(func(p *ui.Painter, r ui.Rect) {
		step := (r.W + 2) / count
		for i := range count {
			cell := ui.Rect{X: r.X + float32(i)*step, Y: r.Y + 2, W: step - 2, H: r.H - 4}
			p.Fill(cell, track, 1)
			fraction := min(1, float32(percent*count/100)-float32(i))
			if fraction > 0 {
				cell.W *= fraction
				color := blue.Mix(ink, float32(i)/(count-1))
				p.FillGradient(cell, ui.LinearGradient{From: color, To: color.Alpha(.58), Angle: 180}, 1)
			}
		}
	})
}
