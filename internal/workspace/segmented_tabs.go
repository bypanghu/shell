package workspace

import (
	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo/ui"
)

// The monitor uses equal shares of a resizable track. Animate in tab units
// there, so dragging the splitter never leaves the thumb behind its label.
func segmentedTabs(c *ui.Context, section *int, colors config.Palette, label string, names []string, compact bool) {
	const gap, inset, height = 2, 3, 28
	tabs := ui.TabsBase(c, section, len(names))
	track := tabs.List.Label(label).Height(height + 2*inset).Padding(inset).Gap(gap).Radius(trackCornerRadius).
		Background(parseColor(colors.SegTrack))
	if compact {
		track.Grow(1).MinWidth(0)
	}
	var x, width, position float32
	track.Children(func() {
		for i, name := range names {
			tab := tabs.Tab(i).Height(height).Center().Radius(appCornerRadius)
			if compact {
				tab.Label(name + "监控").Grow(1).Basis(0).MinWidth(0)
			} else {
				w, _ := c.MeasureText(0, ui.Span{Text: name})
				w += 28
				tab.Label(name).Width(w)
				if i == *section {
					x, width = position, w
				}
				position += w + gap
			}
			if i != *section {
				applyControlFeedback(tab, c.Theme(), false)
			}
			tab.Children(func() {
				text := ui.Text(c, name).TextColor(parseColor(colors.Text)).SingleLine()
				if compact {
					text.FontSize(12)
				}
			})
		}
	})
	track.Changed()
	if compact {
		x = float32(*section)
	}
	x = track.Spring("thumb-x", x)
	width = track.Spring("thumb-width", width)
	thumb, border := parseColor(colors.SegThumb), parseColor(colors.Border)
	track.Draw(func(p *ui.Painter, r ui.Rect) {
		offset, w := x, width
		if compact {
			step := (r.W - 2*inset + gap) / float32(len(names))
			offset, w = x*step, step-gap
		}
		rect := ui.Rect{X: r.X + inset + offset, Y: r.Y + inset, W: w, H: height}
		p.Fill(rect, thumb, appCornerRadius)
		p.Stroke(rect, border, appCornerRadius, 1)
	})
}
