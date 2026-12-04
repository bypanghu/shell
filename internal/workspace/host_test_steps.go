package workspace

import "github.com/egoist/mygo/ui"

type stepState uint8

const (
	stepWaiting stepState = iota
	stepRunning
	stepDone
	stepFailed
)

func (v *hostTestDialog) summary() string {
	switch {
	case v.running:
		return "测试中…"
	case v.sshState == stepDone:
		return "已通过"
	default:
		return "未通过"
	}
}

func testStep(c *ui.Context, title, detail string, state stepState) {
	color := c.Theme().TextMuted
	switch state {
	case stepRunning:
		color = c.Theme().Accent
	case stepDone:
		color = c.Theme().Success
	case stepFailed:
		color = c.Theme().Danger
	}
	ui.Row(c).Gap(10).Padding(10, 12).AlignItems(ui.Center).Radius(appCornerRadius).Background(c.Theme().Background).Border(1, c.Theme().Border).Children(func() {
		ui.Box(c).Width(6).Height(6).Radius(3).Background(color)
		ui.Text(c, title).Width(112).FontWeight(600)
		ui.Text(c, detail).Grow(1).TextColor(c.Theme().TextMuted)
	})
}
