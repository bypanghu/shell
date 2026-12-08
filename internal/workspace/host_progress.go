package workspace

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

// Progress belongs to one connection attempt and is only updated on the UI thread.
type hostAttempt struct {
	index      int
	permission bool
	cancel     context.CancelFunc
	address    string
	started    time.Time
	lines      []string
	failure    string
	follow     bool
	zoom       dialogZoom
}

func (a *hostAttempt) record(message string) {
	const maxLines = 64
	if len(a.lines) == maxLines {
		a.lines = a.lines[1:]
	}
	a.lines = append(a.lines, fmt.Sprintf("[%6.2fs] %s", time.Since(a.started).Seconds(), message))
	a.follow = true
}

func (w *workspace) failHostAttempt(a *hostAttempt, message string) {
	a.cancel()
	a.failure = message
	a.record(message)
	w.refresh()
}

func (w *workspace) hostProgressView(c *ui.Context, a *hostAttempt) {
	title := "正在连接 SSH"
	if a.failure != "" {
		title = "SSH 连接失败"
	}
	zoomDialog(c, &a.zoom, zoomDialogOptions{title: title, width: 560, height: 340, close: w.cancelHostAttempt}, func(_ ui.Element) {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Padding(16, 20).Children(func() {
			if a.failure == "" {
				ui.Spinner(c).Label("连接进行中")
			}
			ui.Text(c, title).Role(ui.RoleHeading).FontWeight(600)
		})
		ui.Text(c, a.address).Font("Menlo").SingleLine().Ellipsis("…").Padding(0, 20, 12)
		ui.Divider(c)
		ui.Scroll(c).Label("SSH 调试详情").Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Gap(6).Padding(12, 20).Children(func() {
				for i, line := range a.lines {
					row := ui.Text(c, line).Font("Menlo").FontSize(12)
					if a.follow && i == len(a.lines)-1 {
						row.ScrollIntoView()
						a.follow = false
					}
				}
			})
		})
		ui.Divider(c)
		ui.Row(c).Padding(10, 20).Gap(8).Justify(ui.End).Children(func() {
			if a.failure != "" && w.profilesUI.untrusted != nil {
				ui.Button(c, "核对主机指纹").OnClick(func() {
					p := *w.profilesUI.untrusted
					w.cancelHostAttempt()
					w.startSavedProfile(a.index, p, true)
				})
			}
			label := "取消连接"
			if a.failure != "" {
				label = "关闭"
			}
			ui.Button(c, label).OnClick(w.cancelHostAttempt)
		})
	})
}
