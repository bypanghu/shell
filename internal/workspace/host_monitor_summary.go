package workspace

import (
	"fmt"
	"strings"

	"cyros.com/shell/internal/hostmonitor"
	"github.com/egoist/mygo/ui"
)

var gpuIcon = monitorIcon("M2 4h2v16M4 6h17v11H4M8 17v3h8v-3M15 10h3m-3 3h3M12 11.5a2.5 2.5 0 1 1-5 0 2.5 2.5 0 1 1 5 0")

func monitorSummary(c *ui.Context, m *sessionMonitor) {
	s := &m.reading.sample
	colors := monitorColors(c)
	cpu, gpu := colors.cpu, colors.gpu
	mem, disk := colors.memory, colors.disk
	ui.Row(c).Gap(7).Children(func() {
		cores := ""
		if s.CPU.Logical > 0 {
			cores = fmt.Sprintf("%d 核", s.CPU.Logical)
		}
		monitorMetric(c, cpuIcon, "CPU", cpu, cores, monitorPercent(s.CPU.Percent), s.CPU.Model, func() {
			monitorSegments(c, s.CPU.Percent, cpu)
		})
		if len(s.GPUs) == 0 {
			monitorTile(c.Key("gpu-empty")).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, emptyGPUIcon).Size(43, 34).TextColor(c.Theme().TextMuted)
				ui.Text(c, "未读取到显卡数据").FontSize(11).TextColor(c.Theme().TextMuted).Tooltip("数据来源：nvidia-smi")
			})
		} else {
			g := s.GPUs[0]
			temp := ""
			if g.Temp >= 0 {
				temp = fmt.Sprintf("%.0f°C", g.Temp)
			}
			name := "GPU"
			if len(s.GPUs) > 1 {
				name = fmt.Sprintf("GPU %d", g.Index)
			}
			monitorMetric(c, gpuIcon, name, gpu, temp, monitorPercent(g.Util), g.Model, func() {
				monitorSpark(c, m.history, gpu, 100, func(p monitorPoint) float64 {
					if p.gpuIndex != g.Index {
						return -1
					}
					return p.gpu
				}, monitorPercent)
			})
		}
	})
	ui.Row(c).Gap(7).Children(func() {
		ram := s.Memory
		monitorMetric(c, memoryIcon, "内存", mem, "", monitorPercent(ram.Percent), monitorCapacity(uint64(max(0, ram.Used)), ram.Total, ram.Percent), func() {
			monitorSpark(c, m.history, mem, 100, func(p monitorPoint) float64 { return p.memory }, monitorPercent)
		})
		d := monitorRoot(s)
		available, total := "—", ""
		if d.Total > 0 {
			available = monitorBytes(d.Available)
			total = monitorShortCapacity(d.Total)
		}
		monitorMetric(c, diskIcon, "可用", disk, total, available, "根分区已用 "+monitorPercent(d.Percent), func() {
			ui.Column(c).Height(monitorPlotHeight).AlignItems(ui.Stretch).Justify(ui.Center).Children(func() {
				monitorDiskMeter(c, "根分区", d)
			})
		})
	})
	down, up := colors.networkInks()
	rx, tx := monitorTotals(s)
	rxPeak, txPeak := -1.0, -1.0
	for _, p := range m.history {
		rxPeak = max(rxPeak, p.rx)
		txPeak = max(txPeak, p.tx)
	}
	peak := max(1, rxPeak, txPeak)
	ui.Row(c).Gap(7).Children(func() {
		monitorMetric(c, networkIcon, "网络接收", down, "↓", monitorRate(rx), "5 分钟峰值 "+monitorRate(rxPeak), func() {
			monitorSpark(c, m.history, down, peak, func(p monitorPoint) float64 { return p.rx }, monitorRate)
		})
		monitorMetric(c, networkIcon, "网络发送", up, "↑", monitorRate(tx), "5 分钟峰值 "+monitorRate(txPeak), func() {
			monitorSpark(c, m.history, up, peak, func(p monitorPoint) float64 { return p.tx }, monitorRate)
		})
	})
}

func monitorShortCapacity(bytes uint64) string {
	return strings.Replace(monitorBytes(bytes), ".0 ", " ", 1)
}

func monitorCapacity(used, total uint64, pct float64) string {
	if total == 0 || pct < 0 {
		return "—"
	}
	return monitorBytes(used) + " / " + monitorBytes(total)
}

func monitorTile(c *ui.Context) ui.Element {
	return monitorCard(c).Grow(1).Basis(0).Height(112).Gap(4).Justify(ui.SpaceBetween)
}

func monitorMetric(c *ui.Context, icon *ui.SVG, name string, ink ui.Color, badge, value, caption string, plot func()) {
	monitorTile(c.Key(name)).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Icon(c, icon).Size(13, 13).TextColor(ink).Shrink(0)
			ui.Text(c, name).FontSize(12).SingleLine().Shrink(0)
			ui.Spacer(c)
			if badge != "" {
				monitorBadge(c, badge)
			}
		})
		number, unit := value, ""
		if i := strings.IndexFunc(value, func(r rune) bool { return (r < '0' || r > '9') && r != '.' }); i > 0 {
			number, unit = value[:i], strings.TrimSpace(value[i:])
		}
		ui.Row(c).AlignItems(ui.Baseline).Gap(3).Children(func() {
			ui.Text(c, number).FontSize(22).FontWeight(600).SingleLine()
			if unit != "" {
				ui.Text(c, unit).FontSize(11).FontWeight(600).TextColor(c.Theme().TextMuted).SingleLine()
			}
		})
		plot()
		if caption == "" {
			caption = "—"
		}
		ui.Text(c, caption).FontSize(11).SingleLine().Ellipsis("…").Tooltip(caption).TextColor(c.Theme().TextMuted)
	})
}

func monitorRate(v float64) string {
	if v < 0 {
		return "—"
	}
	for _, unit := range []string{"B/s", "KB/s", "MB/s", "GB/s", "TB/s"} {
		if v < 1000 {
			return fmt.Sprintf("%.0f%s", v, unit)
		}
		v /= 1000
	}
	return "—"
}

func monitorNetworks(c *ui.Context, networks []hostmonitor.Network) {
	ui.Text(c, "网络接口").FontSize(12).FontWeight(600)
	if len(networks) == 0 {
		ui.Text(c, "未读取到网络接口").FontSize(12)
	}
	for _, n := range networks {
		monitorCard(c.Key(n.Name)).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, n.Name).FontSize(12).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(n.Name)
				down, up := monitorColors(c).networkInks()
				ui.Text(c, "↓"+monitorRate(n.RX)).FontSize(11).SingleLine().TextColor(monitorTextInk(c, down))
				ui.Text(c, "↑"+monitorRate(n.TX)).FontSize(11).SingleLine().TextColor(monitorTextInk(c, up))
			})
		})
	}
}

func monitorRoot(s *hostmonitor.Sample) hostmonitor.Disk {
	for _, disk := range s.Disks {
		if disk.Mount == "/" {
			return disk
		}
	}
	return hostmonitor.Disk{Percent: -1}
}

func monitorTotals(s *hostmonitor.Sample) (float64, float64) {
	rx, tx := -1.0, -1.0
	for _, n := range s.Networks {
		if n.RX >= 0 {
			rx = max(0, rx) + n.RX
		}
		if n.TX >= 0 {
			tx = max(0, tx) + n.TX
		}
	}
	return rx, tx
}
