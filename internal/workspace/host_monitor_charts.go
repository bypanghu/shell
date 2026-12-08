package workspace

import (
	"fmt"
	"time"

	"cyros.com/shell/internal/hostmonitor"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
)

func monitorValue(p monitorPoint, memory bool) float64 {
	if memory {
		return p.memory
	}
	return p.cpu
}

func monitorTrend(c *ui.Context, label string, points []monitorPoint, memory bool) {
	c = c.Key(label)
	const horizon = monitorHistoryWindow
	var end time.Time
	latest := "—"
	if n := len(points); n > 0 {
		end = points[n-1].at
		latest = monitorPercent(monitorValue(points[n-1], memory))
	}
	start := end.Add(-horizon)
	for len(points) > 0 && points[0].at.Before(start) {
		points = points[1:]
	}
	ui.Column(c).MinWidth(0).FillWidth().Gap(8).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label+" 使用率趋势").FontSize(12).FontWeight(600).SingleLine()
			ui.Spacer(c)
			ui.Text(c, latest).FontSize(12).SingleLine()
		})
		axes := chart.Axes{}
		left := float32(0)
		if memory {
			left = 32
			axes.Left = []chart.Tick{{At: 0, Label: "0%"}, {At: .5, Label: "50%"}, {At: 1, Label: "100%"}}
			axes.Label = func(_ chart.Side, tick chart.Tick) {
				ui.Text(c, tick.Label).NoWrap().FontSize(11).TextColor(c.Theme().TextMuted)
			}
		}
		var inspected string
		chart.Plot(c, axes, func(area ui.Element) {
			ink := monitorColors(c).cpu
			if memory {
				ink = monitorColors(c).memory
			}
			area.Label(label + "使用率趋势").Description("最近五分钟，纵轴 0% 到 100%")
			inspected = drawMonitorLine(c, area, points, ink, 100, func(p monitorPoint) float64 { return monitorValue(p, memory) }, monitorPercent, memory)
		}).Height(88).FillWidth().Gap(5)
		ui.Row(c).Gap(6).Padding(0, 0, 0, left).Children(func() {
			ui.Text(c, start.Format("15:04:05")).FontSize(11).TextColor(c.Theme().TextMuted)
			ui.Spacer(c)
			if inspected != "" {
				ui.Text(c, inspected).FontSize(11).SingleLine()
			} else if latest == "—" {
				ui.Text(c, "暂无读数").FontSize(11).TextColor(c.Theme().TextMuted)
			}
			ui.Spacer(c)
			ui.Text(c, end.Format("15:04:05")).FontSize(11).TextColor(c.Theme().TextMuted)
		})
	})
}

func monitorDiskMeter(c *ui.Context, name string, d hostmonitor.Disk) {
	const height = 9
	if d.Total == 0 || d.Percent < 0 {
		ui.Box(c).FillWidth().Height(height).Radius(height / 2.0).Background(c.Theme().Border).Label("占用率未知")
		return
	}
	gradient := monitorGradient(c, monitorColors(c).disk)
	ui.Meter(c, d.Percent, 0, 100, nil).FillWidth().Height(height).Radius(height / 2.0).
		Label(name + "已用空间").Tooltip(capacityText(d.Used, d.Total, d.Percent)).
		Draw(func(p *ui.Painter, r ui.Rect) {
			r.W *= min(1, float32(d.Percent/100))
			p.FillGradient(r, gradient, r.H/2)
		})
}

func monitorDiskBar(c *ui.Context, d hostmonitor.Disk) {
	col := ui.Column(c.Key(d.Mount)).MinWidth(0).Gap(4).AlignItems(ui.Stretch)
	pct := monitorPercent(d.Percent)
	if d.Total == 0 {
		pct = "—"
	}
	name := d.Mount
	if name == "" {
		name = "存储"
	}
	col.FillWidth().Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, name).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(d.Mount).FontSize(12).FontWeight(600)
			ui.Text(c, pct).SingleLine().FontSize(12)
		})
		monitorDiskMeter(c, name, d)
		if d.Total > 0 {
			ui.Text(c, fmt.Sprintf("已用 %s / %s", monitorBytes(d.Used), monitorBytes(d.Total))).FontSize(12).TextColor(c.Theme().TextMuted)
		}
	})
}
