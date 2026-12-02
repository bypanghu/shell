package workspace

import (
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// accentPreferences picks the accent the way macOS does: a row of round
// swatches, one checked, moved with the arrow keys as one radio group.
// It edits the draft like every other control; the accent applies on save.
func accentPreferences(cx *core.Scope, d draftSettings) core.Node {
	swatches := make([]core.Node, 0, len(config.Accents))
	for _, a := range config.Accents {
		swatches = append(swatches, accentSwatch(cx, a, d))
	}
	return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
		text("强调色"),
		base.RadioGroup{Label: "强调色", TestID: "accent-picker", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 6}, Children: swatches},
	}}
}

// accentSwatch is a 28pt hit area around a 16pt dot of the accent as it shows
// in the current appearance; the checked one wears a ring in the ink color.
func accentSwatch(cx *core.Scope, a config.Accent, d draftSettings) core.Node {
	checked := func() bool { return d.Get().accent == a.ID }
	return base.Radio{TestID: "accent-" + a.ID, Label: a.Label, Checked: checked,
		OnChange: func(bool) { d.edit(func(v *preferences) { v.accent = a.ID }) },
		Style:    core.Style{Width: core.Pt(28), Height: core.Pt(28), CornerRadius: 14, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		StyleFunc: paint(cx, func(p palette) core.Style {
			style := core.Style{Hover: &core.Style{Background: p.control}, Active: &core.Style{Background: p.selected}, FocusVisible: focusRing(p)}
			if checked() {
				style.BorderWidth, style.BorderColor = 2, p.ink
			}
			return style
		}),
		Children: []core.Node{core.View{
			Style: core.Style{Width: core.Pt(16), Height: core.Pt(16), CornerRadius: 8},
			StyleFunc: func() core.Style {
				hex := a.Light
				if cx.Dark() {
					hex = a.Dark
				}
				return core.Style{Background: parseColor(hex)}
			},
		}},
	}
}
