package workspace

import (
	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo/ui"
)

// The swatches are one keyboard-navigable radio group, editing only the draft.
func accentPreferences(c *ui.Context, accent *string) {
	t := c.Theme()
	ui.Column(c).Gap(8).Children(func() {
		ui.Text(c, "强调色")
		ui.RadioGroup(c, func() {
			for _, a := range config.Accents {
				hex := a.Light
				if t.Dark {
					hex = a.Dark
				}
				swatch := ui.RadioBase(c.Key(a.ID), accent, a.ID).Label(a.Label).Tooltip(a.Label).
					Width(28).Height(28).Shrink(0).Radius(14).Center()
				if *accent == a.ID {
					swatch.Border(2, t.Text)
				} else {
					applyControlFeedback(swatch, t, false)
				}
				swatch.Children(func() {
					ui.Box(c).Width(16).Height(16).Radius(8).Background(parseColor(hex))
				})
			}
		}).Row().Wrap().Gap(6).Label("强调色")
	})
}
