package workspace

import (
	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	appCornerRadius    = 6
	trackCornerRadius  = 8
	panelCornerRadius  = 10
	dialogCornerRadius = 12
)

func panelSurface(c *ui.Context) ui.Color {
	return parseColor(referencePalette(c.Theme().Dark).Panel)
}

func applyControlFeedback(el ui.Element, t *ui.Theme, active bool) {
	switch {
	case active || el.Pressed():
		el.Background(t.SurfacePressed)
	case el.Hovered():
		el.Background(t.SurfaceHover)
	}
}

func controlFill(el ui.Element, t *ui.Theme) ui.Color {
	switch {
	case el.Pressed():
		return t.SurfacePressed
	case el.Hovered():
		return t.SurfaceHover
	default:
		return t.Surface
	}
}

func referencePalette(dark bool) config.Palette {
	if dark {
		return config.CurrentPalette()
	}
	return config.LightPalette()
}

// referenceTheme translates the shared chrome palette into mygo widget roles.
func referenceTheme(accent string, dark bool) *ui.Theme {
	t := ui.LightTheme()
	if dark {
		t = ui.DarkTheme()
	}
	p := referencePalette(dark).WithAccent(accent, dark)
	t.Background, t.Surface = parseColor(p.Shell), parseColor(p.Control)
	t.SurfaceHover, t.SurfacePressed, t.Border = parseColor(p.ControlHover), parseColor(p.Selected), parseColor(p.Border)
	t.Text, t.TextMuted = parseColor(p.Text), parseColor(p.Muted)
	t.Accent, t.AccentText = parseColor(p.Accent), parseColor(p.AccentInk)
	t.AccentHover, t.AccentPressed = parseColor(p.Hover), parseColor(p.Pressed)
	t.Danger, t.Warning, t.Success = parseColor(p.Danger), parseColor(p.Warning), parseColor(p.Success)
	t.Focus, t.Selection, t.Scrollbar = t.Accent, parseColor(p.TerminalSelection), t.TextMuted.Alpha(.35)
	t.Radius, t.FontSize = appCornerRadius, config.FontSize
	return t
}

// applyTheme updates the OS-level appearance (menus and window controls).
// mygo invalidates native UI windows when the effective appearance changes.
func (w *workspace) applyTheme() {
	var source mygo.ThemeSource
	switch w.settings.Appearance {
	case config.AppearanceLight:
		source = mygo.ThemeLight
	case config.AppearanceDark:
		source = mygo.ThemeDark
	default:
		source = mygo.ThemeSystem
	}
	mygo.Theme.SetSource(source)
}

// themeFrame must precede UI construction. Read mygo's default appearance
// before replacing the palette so system mode follows live OS changes.
func (w *workspace) themeFrame(c *ui.Context) {
	dark := c.Theme().Dark
	switch w.settings.Appearance {
	case config.AppearanceLight:
		dark = false
	case config.AppearanceDark:
		dark = true
	}
	t := referenceTheme(w.settings.Accent, dark)
	t.FontSize *= float32(c.Preferences().TextScale)
	c.SetTheme(t)
}
