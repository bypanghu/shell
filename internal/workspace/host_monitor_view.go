package workspace

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"cyros.com/shell/internal/auth"
	"github.com/egoist/mygo/ui"
)

// A single fixed-height line leaves the PTY size unchanged between samples.
func (w *workspace) hostMonitorBar(c *ui.Context) {
	s := w.active
	if s == nil || s.address() == "" || s.source.verify || s.exited() || s.monitor.unsupported {
		return
	}
	m := &s.monitor
	ui.Row(c.Key("host-monitor")).Height(34).Shrink(0).Gap(12).Padding(0, 12).AlignItems(ui.Center).
		Background(panelSurface(c)).BorderWidth(1, 0, 0, 0).BorderColor(c.Theme().Border).Children(func() {
		summary := "正在读取服务器状态…"
		switch {
		case m.run == nil:
			summary = "此会话无法建立独立的监控通道"
		case w.monitor.paused:
			summary = "监控已暂停"
		case m.reading.err != nil:
			summary = monitorErrorMessage(m.reading.err)
		case !m.reading.at.IsZero():
			summary = m.reading.summary()
		}
		ui.Text(c, summary).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").FontSize(12)
		btn := ui.Button(c, "服务器详情").Disabled(m.reading.at.IsZero() || m.reading.err != nil).Shrink(0)
		btn.OnClick(func() { z := zoomFromTrigger(btn); m.details = &z })
	})
	if m.details != nil {
		hostMonitorDetails(c, s)
	}
}

func monitorErrorMessage(err error) string {
	if errors.Is(err, auth.ErrMonitorUnavailable) {
		return "正在等待 SSH 监控通道…"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "采集超时，稍后自动重试"
	}
	return "暂时无法读取服务器状态，将自动重试"
}

func hostMonitorDetails(c *ui.Context, s *session) {
	m := &s.monitor
	close := func() { m.details = nil }
	zoomDialog(c, m.details, zoomDialogOptions{title: "服务器详情", width: 540, height: 340, outside: true, close: close}, func(_ ui.Element) {
		ui.Row(c).Padding(14, 20).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "服务器详情").Role(ui.RoleHeading).FontSize(18).FontWeight(600)
			ui.Text(c, s.name).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").TextColor(c.Theme().TextMuted)
			ui.Button(c, "关闭").OnClick(close)
		})
		ui.Divider(c)
		ui.Scroll(c).Label("服务器资源用量").Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Padding(14, 20).Gap(9).AlignItems(ui.Stretch).Children(func() {
				if r := m.reading; r.err != nil {
					ui.Text(c, monitorErrorMessage(r.err))
				} else {
					r.resourceRows(c)
				}
			})
		})
		ui.Divider(c)
		footer := "只在当前会话活动时采集"
		if !m.reading.at.IsZero() {
			footer = fmt.Sprintf("更新于 %s · 间隔 %d 秒", m.reading.at.Format("15:04:05"), int(monitorInterval.Seconds()))
		}
		ui.Text(c, footer).Padding(9, 20).FontSize(12).TextColor(c.Theme().TextMuted)
	})
}

func monitorRow(c *ui.Context, label, value string) {
	ui.Row(c).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Text(c, label).Width(76).Shrink(0).TextColor(c.Theme().TextMuted)
		ui.Text(c, value).Grow(1).MinWidth(0)
	})
}

func monitorPercent(p float64) string {
	if p < 0 {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", p)
}

func capacityText(used, total uint64, percent float64) string {
	if total == 0 {
		return "未提供"
	}
	if percent < 0 {
		return "总量 " + monitorBytes(total) + " · 已用量未知"
	}
	return fmt.Sprintf("%s / %s（%s）", monitorBytes(used), monitorBytes(total), monitorPercent(percent))
}

func (r monitorReading) summary() string {
	s := &r.sample
	memory := "—"
	if s.Memory.Total > 0 {
		memory = monitorPercent(s.Memory.Percent)
	}
	items := []string{"CPU " + monitorPercent(s.CPU.Percent), "内存 " + memory}
	for _, d := range s.Disks {
		if d.Mount == "/" {
			items = append(items, "根分区 "+monitorPercent(d.Percent))
			break
		}
	}
	if len(s.GPUs) == 1 && s.GPUs[0].Util >= 0 {
		items = append(items, "GPU "+monitorPercent(s.GPUs[0].Util))
	} else if len(s.GPUs) > 0 {
		items = append(items, fmt.Sprintf("%d 张显卡", len(s.GPUs)))
	}
	return strings.Join(items, "     ")
}

func (r monitorReading) resourceRows(c *ui.Context) {
	s := &r.sample
	host := make([]string, 0, 4)
	for _, field := range []string{s.Host.Name, s.Host.OS, s.Host.Kernel, s.Host.Arch} {
		if field != "" {
			host = append(host, field)
		}
	}
	if len(host) > 0 {
		monitorRow(c, "主机", strings.Join(host, " · "))
	}
	if s.Uptime > 0 {
		minutes := int64(s.Uptime / time.Minute)
		monitorRow(c, "运行时间", fmt.Sprintf("%d 天 %d 小时 %d 分钟", minutes/1440, minutes/60%24, minutes%60))
	}
	cpu := []string{monitorPercent(s.CPU.Percent)}
	if s.CPU.Logical > 0 {
		cpu = append(cpu, fmt.Sprintf("%d 个逻辑核心", s.CPU.Logical))
	}
	if s.CPU.Model != "" {
		cpu = append(cpu, s.CPU.Model)
	}
	monitorRow(c, "CPU", strings.Join(cpu, " · "))
	monitorRow(c, "内存", capacityText(uint64(max(0, s.Memory.Used)), s.Memory.Total, s.Memory.Percent))
	if len(s.Disks) == 0 {
		monitorRow(c, "磁盘", "未读取到挂载点")
	}
	for _, disk := range s.Disks {
		monitorRow(c, "磁盘", disk.Mount+" · "+capacityText(disk.Used, disk.Total, disk.Percent))
	}
	if len(s.GPUs) == 0 {
		monitorRow(c, "显卡", "未检测到可读的显卡")
	}
	for _, gpu := range s.GPUs {
		name := gpu.Model
		if name == "" {
			name = strings.TrimSpace(gpu.Vendor + " " + gpu.Driver)
		}
		fields := []string{name}
		if gpu.Util >= 0 {
			fields = append(fields, "使用率 "+monitorPercent(gpu.Util))
		}
		if gpu.MemTotal > 0 {
			total := monitorBytes(uint64(gpu.MemTotal))
			if gpu.MemUsed >= 0 {
				fields = append(fields, "显存 "+monitorBytes(uint64(gpu.MemUsed))+" / "+total)
			} else {
				fields = append(fields, "显存总量 "+total)
			}
		}
		if gpu.Temp >= 0 {
			fields = append(fields, fmt.Sprintf("%.0f °C", gpu.Temp))
		}
		monitorRow(c, fmt.Sprintf("显卡 %d", gpu.Index), strings.Join(fields, " · "))
	}
	for _, warning := range s.Warnings {
		monitorRow(c, "采集提示", warning)
	}
}

func monitorBytes(n uint64) string {
	value := float64(n)
	for _, unit := range []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"} {
		if value < 1024 {
			if unit == "B" {
				return fmt.Sprintf("%d B", n)
			}
			return fmt.Sprintf("%.1f %s", value, unit)
		}
		value /= 1024
	}
	return "—"
}
