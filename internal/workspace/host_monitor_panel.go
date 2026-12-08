package workspace

import (
	"fmt"
	"strings"
	"time"

	"cyros.com/shell/internal/hostmonitor"
	"github.com/egoist/mygo/ui"
)

type monitorPalette struct{ disk, memory, gpu, cpu ui.Color }

func (p monitorPalette) networkInks() (rx, tx ui.Color) { return p.disk, p.cpu }

func monitorColors(c *ui.Context) monitorPalette {
	if c.Theme().Dark {
		return monitorPalette{ui.Hex("#259DCE"), ui.Hex("#CB7E26"), ui.Hex("#A079F2"), ui.Hex("#72A541")}
	}
	return monitorPalette{ui.Hex("#0075A3"), ui.Hex("#A65000"), ui.Hex("#7950BF"), ui.Hex("#498023")}
}

func monitorTextInk(c *ui.Context, ink ui.Color) ui.Color {
	if c.Theme().Dark {
		return ink.Mix(c.Theme().Text, .25)
	}
	return ink
}

func monitorIcon(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linejoin="round" stroke-linecap="round"><path d="` + path + `"/></svg>`))
}

var (
	cpuIcon      = monitorIcon("M5 5h14v14H5z M9 9h6v6H9z M9 2v3m6-3v3M9 19v3m6-3v3M2 9h3m-3 6h3M19 9h3m-3 6h3")
	memoryIcon   = monitorIcon("M2 4h20v6H2z M2 14h20v6H2z M5 7h1m-1 10h1")
	diskIcon     = monitorIcon("M2 13l4-9h12l4 9v7H2z M2 13h20M6 16.5h1m3 0h1")
	networkIcon  = monitorIcon("M2 8Q12 0 22 8M5 12Q12 6 19 12M8 16Q12 12 16 16M11 20h2")
	collapseIcon = monitorIcon("M15 5l-7 7 7 7")
)

func monitorCard(c *ui.Context) ui.Element {
	surface := panelSurface(c)
	if c.Theme().Dark {
		surface = ui.Hex("#2B2928")
	}
	return ui.Column(c).MinWidth(0).Padding(10).Gap(6).AlignItems(ui.Stretch).Radius(panelCornerRadius).Background(surface)
}

var monitorSections = [...]string{"综合", "CPU", "显卡", "内存", "磁盘", "网络"}

func hostMonitorDetails(c *ui.Context, d *monitorPanel, close func()) {
	m := &d.owner.monitor
	ground := c.Theme().Background
	if c.Theme().Dark {
		ground = ui.Hex("#1D1C1C")
	}
	panel := ui.Column(c).Fill().AlignItems(ui.Stretch).Background(ground)
	// Don't intercept Esc while the user is working in Vim or another TUI.
	if panel.FocusWithin() && c.Shortcut(0, ui.KeyEscape) {
		close()
		return
	}
	panel.Children(func() {
		palette := referencePalette(c.Theme().Dark)
		workspaceTabRow(c, palette).Padding(0, 8).Gap(4).Children(func() {
			segmentedTabs(c, &d.section, palette, "服务器监控", monitorSections[:], true)
			headerAction(c, collapseIcon, "关闭服务器详情", "收起详情", false, close)
		})
		ui.Scroll(c.Key(d.section)).Label("服务器资源用量").Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Padding(12, 10).AlignItems(ui.Stretch).Gap(7).Children(func() {
				if m.reading.err != nil {
					ui.Text(c, monitorErrorMessage(m.reading.err)).Role(ui.RoleStatus)
					return
				}
				if m.reading.at.IsZero() {
					ui.Text(c, "等待服务器采样…")
					return
				}
				monitorHostCard(c, d.owner)
				d.resources(c)
				for _, warning := range m.reading.sample.Warnings {
					monitorRow(c, "采集提示", warning)
				}
			})
		})
		if !m.reading.at.IsZero() && m.reading.err == nil {
			ui.Divider(c)
			ui.Text(c, "最近采样  "+m.reading.at.Format("15:04:05")).Padding(8, 12).FontSize(11).TextColor(c.Theme().TextMuted)
		}
	})
}

func monitorBadge(c *ui.Context, text string) ui.Element {
	return ui.Text(c, text).MinWidth(0).FontSize(11).SingleLine().Ellipsis("…").Tooltip(text).
		Padding(2, 5).Radius(4).Background(c.Theme().Text.Mix(c.Theme().Background, .92))
}

func monitorHostCard(c *ui.Context, s *session) {
	r := &s.monitor.reading.sample
	h := r.Host
	title := s.name
	if title == "" {
		title = s.address()
	}
	address := s.address()
	if s.source.user != "" {
		address = s.source.user + "@" + address
	}
	system := strings.Join(strings.Fields(h.Name+" "+h.OS+" "+h.Kernel+" "+h.Arch), " ")
	ui.Column(c).Padding(2, 3, 5).Gap(8).AlignItems(ui.Stretch).Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, memoryIcon).Size(20, 20).TextColor(monitorColors(c).memory)
			ui.Text(c, title).MinWidth(0).SingleLine().Ellipsis("…").FontSize(20).FontWeight(600).Role(ui.RoleHeading).Tooltip(title)
			if title != address {
				ui.Text(c, address).MinWidth(0).SingleLine().Ellipsis("…").FontSize(12).TextColor(c.Theme().TextMuted).Tooltip(address)
			}
		})
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			if r.CPU.Logical > 0 {
				monitorBadge(c, fmt.Sprintf("%d 核", r.CPU.Logical))
			}
			if r.Memory.Total > 0 {
				monitorBadge(c, monitorShortCapacity(r.Memory.Total))
			}
			if system != "" {
				os := h.OS
				if os == "" {
					os = system
				}
				monitorBadge(c, os).Tooltip(system)
			}
			if r.Uptime > 0 {
				mins := int64(r.Uptime / time.Minute)
				value := fmt.Sprintf("%d天%d小时", mins/1440, mins/60%24)
				if mins < 1440 {
					value = fmt.Sprintf("%d小时%d分", mins/60, mins%60)
				}
				monitorBadge(c, "运行时间 "+value)
			}
		})
	})
}

func (d *monitorPanel) resources(c *ui.Context) {
	m := &d.owner.monitor
	s := &m.reading.sample
	switch monitorSections[d.section] {
	case "综合":
		monitorSummary(c, m)
		monitorDisks(c, s.Disks)
		monitorNetworks(c, s.Networks)
	case "CPU":
		monitorCard(c).Children(func() { monitorTrend(c, "CPU", m.history, false) })
		if s.CPU.Model != "" {
			monitorRow(c, "处理器", s.CPU.Model)
		}
		if s.CPU.Logical > 0 {
			monitorRow(c, "逻辑核心", fmt.Sprint(s.CPU.Logical))
		}
	case "显卡":
		m.reading.gpuRows(c)
	case "内存":
		monitorCard(c).Children(func() { monitorTrend(c, "内存", m.history, true) })
		monitorRow(c, "已用 / 总量", capacityText(uint64(max(0, s.Memory.Used)), s.Memory.Total, s.Memory.Percent))
		if s.Memory.Available >= 0 && s.Memory.Total > 0 {
			monitorRow(c, "可用", monitorBytes(uint64(s.Memory.Available)))
		}
	case "磁盘":
		monitorDisks(c, s.Disks)
	case "网络":
		monitorNetworks(c, s.Networks)
	}
}

func monitorDisks(c *ui.Context, disks []hostmonitor.Disk) {
	ui.Text(c, "磁盘分区").FontSize(12).FontWeight(600)
	if len(disks) == 0 {
		ui.Text(c, "未读取到挂载点").FontSize(12)
	}
	for _, disk := range disks {
		monitorCard(c.Key(disk.Mount)).Children(func() { monitorDiskBar(c, disk) })
	}
}
