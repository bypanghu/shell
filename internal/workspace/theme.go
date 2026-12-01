package workspace

import (
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
)

const appCornerRadius core.Points = 6

type palette struct {
	ground, surface, control, selected, border, ink, muted core.Color
}

var darkColors, lightColors = config.CurrentPalette(), config.LightPalette()
var darkChrome, lightChrome = chromePalette(darkColors), chromePalette(lightColors)

func chromePalette(reference config.Palette) palette {
	return palette{
		ground:   parseColor(reference.Shell),
		surface:  parseColor(reference.Panel),
		control:  parseColor(reference.Control),
		selected: parseColor(reference.Selected),
		border:   parseColor(reference.Border),
		ink:      parseColor(reference.Text),
		muted:    parseColor(reference.Muted),
	}
}

// Native controls and custom-painted views share each appearance's colors.
func referenceTheme() *core.Theme {
	th := core.DefaultTheme()
	th.Radius = appCornerRadius
	setPalette(&th.Light, lightColors, lightChrome)
	setPalette(&th.Dark, darkColors, darkChrome)
	return th
}

func setPalette(p *core.Palette, reference config.Palette, chrome palette) {
	danger, success, info := parseColor(reference.ANSI[1]), parseColor(reference.ANSI[2]), parseColor(reference.ANSI[4])
	terminal := parseColor(reference.Terminal)
	p.Background, p.Surface = chrome.ground, chrome.surface
	p.SurfaceHover, p.SurfacePressed, p.Border = chrome.control, chrome.selected, chrome.border
	p.Text, p.TextMuted = chrome.ink, chrome.muted
	p.Accent, p.AccentText, p.AccentHover, p.AccentPressed = appAccent, appAccentInk, appAccentHover, appAccentPressed
	p.Danger, p.Warning, p.Success = danger, appAccent, success
	p.Focus, p.Selection, p.Scrollbar = appAccent, parseColor(reference.TerminalSelection), chrome.muted.Faded(.35)
	for role, color := range map[string]core.Color{
		"inset": terminal, "raised": chrome.control, "field": chrome.control, "fieldBorder": chrome.border,
		"line": chrome.border, "faint": chrome.muted, "accentFill": appAccent,
		"light": appAccent, "onLight": appAccentInk, "track": chrome.selected, "knob": chrome.ink,
		"code": chrome.ink, "info": info, "down": danger,
		"foreground": chrome.ink, "card": chrome.surface, "card-foreground": chrome.ink,
		"popover": chrome.surface, "popover-foreground": chrome.ink,
		"primary": appAccent, "primary-foreground": appAccentInk,
		"secondary": chrome.control, "secondary-foreground": chrome.ink,
		"muted": chrome.control, "muted-foreground": chrome.muted, "accent-foreground": appAccentInk,
		"destructive": danger, "input": chrome.border, "ring": appAccent,
		"sidebar": chrome.surface, "sidebar-foreground": chrome.ink,
		"sidebar-primary": appAccent, "sidebar-primary-foreground": appAccentInk,
		"sidebar-accent": chrome.selected, "sidebar-accent-foreground": chrome.ink,
		"sidebar-border": chrome.border, "sidebar-ring": appAccent,
	} {
		p.SetColor(role, color)
	}
}

func paletteFor(cx *core.Scope) palette {
	if cx.Dark() {
		return darkChrome
	}
	return lightChrome
}

func paint(cx *core.Scope, style func(palette) core.Style) func() core.Style {
	return func() core.Style { return style(paletteFor(cx)) }
}

func roundedPaint(cx *core.Scope, style func(palette) core.Style) func() core.Style {
	base := paint(cx, style)
	return func() core.Style { s := base(); s.CornerRadius = appCornerRadius; return s }
}

// Tint secondary controls without flooding the neutral chrome with gold.
func activeFill(cx *core.Scope) core.Color { return tint(paletteFor(cx).surface, appAccent, 12) }

func groundStyle(p palette) core.Style  { return core.Style{Background: p.ground} }
func surfaceStyle(p palette) core.Style { return core.Style{Background: p.surface} }
func mutedStyle(p palette) core.Style   { return core.Style{Color: p.muted} }
