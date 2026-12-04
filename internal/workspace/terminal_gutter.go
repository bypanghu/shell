package workspace

import (
	"strconv"

	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/terminalread"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

const terminalGutterWidth = 40

// Paint after the plugin so the gutter uses exactly the row height and
// scrollback position it used for this frame. Numbers never enter selection.
func drawTerminalGutter(p *ui.Painter, r ui.Rect, term *terminal.Terminal, palette config.Palette) {
	r.W = min(r.W, terminalGutterWidth)
	bg, fg := ui.Hex(palette.Terminal), ui.Hex(palette.Text)
	p.Fill(r, bg.Mix(fg, .05), 0)
	p.Fill(ui.Rect{X: r.X + r.W - 1, Y: r.Y, W: 1, H: r.H}, bg.Mix(fg, .16), 0)
	g, ok := terminalread.PaintedGrid(term)
	if !ok {
		return
	}
	label := ui.Span{Font: "monospace", Size: min(11, g.Height), Color: bg.Mix(fg, .7)}
	p.Clip(r, 0, func() {
		for i := range g.Rows {
			label.Text = strconv.Itoa(g.First + i)
			width, height := p.MeasureText(0, label)
			p.RichText(r.X+r.W-5-width, r.Y+g.Top+float32(i)*g.Height+(g.Height-height)/2, 0, label)
		}
	})
}
