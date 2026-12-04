package workspace

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The thumb belongs to the persistent track, not to either page. A second
// click during travel therefore retargets the same spring without a jump.
func (w *workspace) headerNavigation(c *ui.Context) {
	const gap, inset, height = 2, 3, 30
	p := referencePalette(c.Theme().Dark)
	track := ui.Row(c.Key("workspace-navigation")).Label("工作区").FocusGroup(ui.Horizontal).
		Height(height + 2*inset).Padding(inset).Gap(gap).Radius(trackCornerRadius).Background(parseColor(p.SegTrack))
	var x, width float32
	position := float32(inset)
	track.Children(func() {
		for _, item := range []struct{ label, page string }{{"终端", ""}, {"主机", "profiles"}} {
			textWidth, _ := c.MeasureText(0, ui.Span{Text: item.label})
			buttonWidth := textWidth + 26
			active := w.page == item.page
			if active {
				x, width = position, buttonWidth
			}
			position += buttonWidth + gap
			button := ui.ButtonBase(c.Key(item.page)).Label(item.label).Checked(active).
				Width(buttonWidth).Height(height).Radius(appCornerRadius).Center()
			if !active {
				applyControlFeedback(button, c.Theme(), false)
			}
			button.Children(func() { ui.Text(c, item.label).TextColor(parseColor(p.Text)).SingleLine() })
			button.OnClick(func() { w.show(item.page) })
		}
	})
	if width == 0 { // Neither workspace is selected on the settings page.
		return
	}
	motion := ui.SpringOptions{Duration: 180 * time.Millisecond}
	x, width = track.Spring("thumb-x", x, motion), track.Spring("thumb-width", width, motion)
	track.Draw(func(painter *ui.Painter, r ui.Rect) {
		thumb := ui.Rect{X: r.X + x, Y: r.Y + inset, W: width, H: height}
		painter.Fill(thumb, parseColor(p.SegThumb), appCornerRadius)
		painter.Stroke(thumb, parseColor(p.Border), appCornerRadius, 1)
	})
}
