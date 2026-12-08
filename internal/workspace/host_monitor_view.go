package workspace

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"cyros.com/shell/internal/auth"
	"github.com/egoist/mygo/ui"
)

func monitorErrorMessage(err error) string {
	if errors.Is(err, auth.ErrMonitorUnavailable) {
		return "正在等待 SSH 监控通道…"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "采集超时，稍后自动重试"
	}
	return "暂时无法读取服务器状态，将自动重试"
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

var emptyGPUIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 72 56" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round" stroke-linecap="round">
<path d="M6 11h4v34h4M10 15h49a4 4 0 0 1 4 4v14M10 40h32M19 40v5h19v-5M15 21v5m0 4v4"/>
<circle cx="31" cy="27.5" r="9"/><path d="M31 25v-3m0 8v3m-2.5-5.5h-3m8 0h3M47 22h9m-9 5h6"/>
<circle cx="55" cy="41" r="9"/><path d="M51 41h8"/></svg>`))

func (r monitorReading) gpuRows(c *ui.Context) {
	s := &r.sample
	if len(s.GPUs) == 0 {
		ui.Column(c).FillWidth().Padding(36, 0).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, emptyGPUIcon).Size(72, 56).TextColor(c.Theme().TextMuted)
			ui.Text(c, "未读取到显卡数据").FontSize(14).FontWeight(600).Role(ui.RoleStatus)
			ui.Text(c, "数据来源：nvidia-smi").FontSize(12).TextColor(c.Theme().TextMuted)
		})
		return
	}
	for _, gpu := range s.GPUs {
		name := gpu.Model
		if name == "" {
			name = gpu.Vendor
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
