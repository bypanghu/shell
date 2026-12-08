package workspace

import "github.com/egoist/mygo/ui"

var expandMonitorIcon = monitorIcon("M9 5l7 7-7 7")

func monitorRailCard(c *ui.Context, label, tip string, expand func()) ui.Element {
	card := ui.ButtonBase(c.Key(label)).Column().FillWidth().Padding(6, 0).Gap(4).Radius(appCornerRadius).
		Background(panelSurface(c)).Label(label).Tooltip(tip + " · 展开服务器详情").OnClick(expand)
	applyControlFeedback(card, c.Theme(), false)
	return card
}

func monitorRail(c *ui.Context, m *sessionMonitor, expand func()) {
	colors := monitorColors(c)
	ui.Column(c).Width(monitorRailWidth).Shrink(0).AlignItems(ui.Stretch).Background(c.Theme().Background).Children(func() {
		workspaceTabRow(c, referencePalette(c.Theme().Dark)).Center().Children(func() {
			headerAction(c, expandMonitorIcon, "服务器详情", "展开服务器详情", false, expand)
		})
		ui.Column(c).Padding(8, 3).Gap(6).AlignItems(ui.Center).Children(func() {
			r := &m.reading
			if r.err != nil {
				ui.Text(c, "重试中").FontSize(12).Tooltip(monitorErrorMessage(r.err)).Role(ui.RoleStatus)
				return
			}
			if r.at.IsZero() {
				ui.Spinner(c).Label("等待服务器采样")
				return
			}
			metric := func(label string, icon *ui.SVG, ink ui.Color, value float64) {
				text := monitorPercent(value)
				monitorRailCard(c, label+"使用率", label+" · "+text, expand).Children(func() {
					ui.Icon(c, icon).Size(17, 17).TextColor(ink)
					ui.Text(c, text).FontSize(12).FontWeight(600).TextColor(monitorTextInk(c, ink))
				})
			}
			s := &r.sample
			metric("CPU", cpuIcon, colors.cpu, s.CPU.Percent)
			metric("内存", memoryIcon, colors.memory, s.Memory.Percent)
			metric("根分区", diskIcon, colors.disk, monitorRoot(s).Percent)
			rx, tx := monitorTotals(s)
			down, up := colors.networkInks()
			monitorRailCard(c, "网络收发", "网络 · 接收 / 发送", expand).Children(func() {
				ui.Icon(c, networkIcon).Size(17, 17).TextColor(down)
				rxText, txText := monitorRate(rx), monitorRate(tx)
				size := float32(11)
				if max(len(rxText), len(txText)) >= 7 {
					size = 10
				}
				ui.Text(c, "↓"+rxText).FontSize(size).SingleLine().TextColor(monitorTextInk(c, down))
				ui.Text(c, "↑"+txText).FontSize(size).SingleLine().TextColor(monitorTextInk(c, up))
			})
		})
	})
}
