package workspace

import (
	"time"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
)

const appCornerRadius core.Points = 6

type palette struct {
	ground, surface, editor, control, controlHover, controlText core.Color
	selected, border, ink, muted, segTrack, segThumb            core.Color
	accent, accentInk, accentHover, accentPressed, selectedInk  core.Color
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
		accent:   parseColor(reference.Accent), accentInk: parseColor(reference.AccentInk),
		accentHover: parseColor(reference.Hover), accentPressed: parseColor(reference.Pressed),
		selectedInk: parseColor(reference.SelectedInk), editor: parseColor(reference.Editor),
		controlHover: parseColor(reference.ControlHover), controlText: parseColor(reference.ControlText),
		segTrack: parseColor(reference.SegTrack), segThumb: parseColor(reference.SegThumb),
	}
}

// Native controls and custom-painted views share each appearance's colors.
// The theme is built for the saved accent; a changed accent is set as a new
// theme rather than edited in place.
func referenceTheme(accent string) *core.Theme {
	th := core.DefaultTheme()
	th.Radius = appCornerRadius
	light, dark := lightColors.WithAccent(accent, false), darkColors.WithAccent(accent, true)
	setPalette(&th.Light, light, chromePalette(light))
	setPalette(&th.Dark, dark, chromePalette(dark))
	return th
}

func setPalette(p *core.Palette, reference config.Palette, chrome palette) {
	danger, success, info := parseColor(reference.Danger), parseColor(reference.Success), chrome.accent
	terminal := parseColor(reference.Terminal)
	p.Background, p.Surface = chrome.ground, chrome.surface
	p.SurfaceHover, p.SurfacePressed, p.Border = chrome.controlHover, chrome.selected, chrome.border
	p.Text, p.TextMuted = chrome.ink, chrome.muted
	p.Accent, p.AccentText, p.AccentHover, p.AccentPressed = chrome.accent, chrome.accentInk, chrome.accentHover, chrome.accentPressed
	p.Danger, p.Warning, p.Success = danger, parseColor(reference.Warning), success
	p.Focus, p.Selection, p.Scrollbar = chrome.accent, parseColor(reference.TerminalSelection), chrome.muted.Faded(.35)
	for role, color := range map[string]core.Color{
		"inset": terminal, "raised": chrome.control, "field": chrome.control, "fieldBorder": chrome.border,
		"line": chrome.border, "faint": chrome.muted, "accentFill": chrome.accent,
		"light": chrome.accent, "onLight": chrome.accentInk, "track": chrome.selected, "knob": chrome.ink,
		"code": chrome.ink, "info": info, "down": danger, "seg-thumb": chrome.segThumb,
		"foreground": chrome.ink, "card": chrome.surface, "card-foreground": chrome.ink,
		"popover": chrome.surface, "popover-foreground": chrome.ink,
		"primary": chrome.accent, "primary-foreground": chrome.accentInk,
		"secondary": chrome.control, "secondary-foreground": chrome.ink,
		"muted": chrome.control, "muted-foreground": chrome.muted, "accent-foreground": chrome.accentInk,
		"destructive": danger, "input": chrome.border, "ring": chrome.accent,
		"sidebar": chrome.surface, "sidebar-foreground": chrome.ink,
		"sidebar-primary": chrome.accent, "sidebar-primary-foreground": chrome.accentInk,
		"sidebar-accent": chrome.selected, "sidebar-accent-foreground": chrome.selectedInk,
		"sidebar-border": chrome.border, "sidebar-ring": chrome.accent,
	} {
		p.SetColor(role, color)
	}
}

// paletteFor reads the accent roles from the theme, so custom-painted views
// repaint together with the native controls when the accent changes.
func paletteFor(cx *core.Scope) palette {
	p, src := lightChrome, cx.Theme().Light
	if cx.Dark() {
		p, src = darkChrome, cx.Theme().Dark
	}
	p.accent, p.accentInk, p.accentHover, p.accentPressed = src.Accent, src.AccentText, src.AccentHover, src.AccentPressed
	return p
}

func paint(cx *core.Scope, style func(palette) core.Style) func() core.Style {
	return func() core.Style { return style(paletteFor(cx)) }
}

func roundedPaint(cx *core.Scope, style func(palette) core.Style) func() core.Style {
	base := paint(cx, style)
	return func() core.Style { s := base(); s.CornerRadius = appCornerRadius; return s }
}

func activeFill(cx *core.Scope) core.Color { return paletteFor(cx).selected }

func focusRing(p palette) *core.Style {
	return &core.Style{OutlineWidth: 2, OutlineOffset: 2, OutlineColor: p.accent}
}

func controlMotion(cx *core.Scope) core.Transition {
	if cx.Env().ReduceMotion() {
		return core.Transition{}
	}
	return core.Transition{Duration: 120 * time.Millisecond, Easing: core.EaseOut, Properties: core.TransitionBackground | core.TransitionBorder}
}

func groundStyle(p palette) core.Style  { return core.Style{Background: p.ground} }
func surfaceStyle(p palette) core.Style { return core.Style{Background: p.surface} }
func mutedStyle(p palette) core.Style   { return core.Style{Color: p.muted} }
