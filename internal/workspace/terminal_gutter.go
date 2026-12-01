package workspace

import (
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
)

const terminalPaddingY = 8

// Number physical rows within the retained buffer, including soft wraps.
// Drawing outside the terminal keeps labels out of selection and PTY input.
func terminalGutter(cx *core.Scope, view terminal.View, rows func() int, offset func() core.Points) core.Node {
	font := view.Font
	if font.Family == "" {
		font.Family = core.FontMonospace
	}
	return core.Canvas{
		TestID: "terminal-line-numbers",
		Style:  core.Style{Width: core.Pt(36), FlexShrink: 0, PointerEvents: core.PointerEventsNone},
		Draw: func(d *core.Drawing, size core.Size) {
			th := view.Theme
			if cx.Env().Dark() {
				th = view.DarkTheme
			}
			w, h := float32(size.Width), float32(size.Height)
			d.SetFillColor(tint(th.Background, th.Foreground, 5)).FillRect(0, 0, w, h)
			d.SetFillColor(tint(th.Background, th.Foreground, 16)).FillRect(w-1, 0, 1, h)
			n := rows()
			if n <= 0 {
				return
			}
			activeFont := font
			if points := view.Ref.FontSize(); points > 0 {
				activeFont.Size = points
			}
			// Match the native grid's cell-height calculation, including changes
			// from the terminal's built-in zoom shortcuts.
			m := d.TextMetrics("M", activeFont)
			cellHeight := max(float32(math.Ceil(float64(max(m.LineHeight, m.Ascent+m.Descent)))), 1)
			label := core.Font{Family: core.FontMonospace, Size: min(max(activeFont.Size, 1), 11)}
			lm := d.TextMetrics("0", label)
			baseline := (cellHeight-lm.Ascent-lm.Descent)/2 + lm.Ascent
			digitWidth := d.MeasureText("00000000", label) / 8
			d.SetFillColor(tint(th.Background, th.Foreground, 70))
			// NSGo snaps native scroll offsets to the nearest terminal row.
			first := 1 + max(0, int(math.Round(float64(offset())/float64(cellHeight))))
			for i := range n {
				y := terminalPaddingY + float32(i)*cellHeight
				if y >= h {
					break
				}
				text := strconv.Itoa(first + i)
				d.FillText(text, w-7-float32(len(text))*digitWidth, y+baseline, label)
			}
		},
	}
}
