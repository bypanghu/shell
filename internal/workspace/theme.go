package workspace

import (
	"github.com/nsgo-dev/nsgo/core"
)

// Bind only paint to the effective window appearance. A system change must not
// rebuild input fields, discard a draft, or take focus away from the PTY.
type palette struct {
	ground, surface, control, selected, border, ink, muted core.Color
}

// Window chrome follows appearance only, never the app accent or terminal palette.
var light = palette{
	ground:   core.RGB(0xf5f7f9),
	surface:  core.RGB(0xffffff),
	control:  core.RGB(0xeef1f5),
	selected: core.RGB(0xe2e7ee),
	border:   core.RGB(0xdbe1e8),
	ink:      core.RGB(0x181c22),
	muted:    core.RGB(0x5c6672),
}

var dark = palette{
	ground:   core.RGB(0x15181d),
	surface:  core.RGB(0x1d2128),
	control:  core.RGB(0x272c35),
	selected: core.RGB(0x323844),
	border:   core.RGB(0x2d333d),
	ink:      core.RGB(0xf2f5f8),
	muted:    core.RGB(0x98a2b0),
}

func paint(cx *core.Scope, style func(palette) core.Style) func() core.Style {
	return func() core.Style {
		if cx.Dark() {
			return style(dark)
		}
		return style(light)
	}
}
func roundedPaint(cx *core.Scope, style func(palette) core.Style) func() core.Style {
	base := paint(cx, style)
	return func() core.Style { s := base(); s.CornerRadius = cx.Theme().Radius; return s }
}

// Tint secondary controls subtly without coloring the neutral window or tab strip.
func activeFill(cx *core.Scope) core.Color {
	if cx.Dark() {
		return tint(dark.surface, appAccent, 24)
	}
	return tint(light.surface, appAccent, 16)
}

func groundStyle(p palette) core.Style  { return core.Style{Background: p.ground} }
func surfaceStyle(p palette) core.Style { return core.Style{Background: p.surface} }
func mutedStyle(p palette) core.Style   { return core.Style{Color: p.muted} }
func appearance(mode string) core.Appearance {
	switch mode {
	case "light":
		return core.AppearanceLight
	case "dark":
		return core.AppearanceDark
	default:
		return core.AppearanceSystem
	}
}
