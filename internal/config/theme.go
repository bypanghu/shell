package config

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Palette maps Magpie's CSS roles to native controls and terminal colors.
// All colors are #RRGGBB. ANSI has eight normal colors, then eight bright ones.
type Palette struct {
	Shell, Panel, Editor, Terminal, Border          string
	Text, Muted, ControlText, Control, ControlHover string
	Accent, AccentInk, Hover, Pressed               string
	Selected, SelectedInk, SegTrack, SegThumb       string
	TerminalSelection                               string
	Success, Warning, Danger                        string
	ANSI                                            [16]string
}

const FontSize = 12

func LightPalette() Palette {
	return Palette{
		Shell: "#F4F4F6", Panel: "#FFFFFF", Editor: "#F9F9FB", Terminal: "#FFFFFF", Border: "#E3E3E8",
		Text: "#1C1C21", Muted: "#85858D", ControlText: "#63636B", Control: "#F1F1F4", ControlHover: "#E9E9EE",
		Accent: "#4F46E5", AccentInk: "#FFFFFF", Hover: "#473FCE", Pressed: "#3F38B7",
		Selected: "#E9E9EE", SelectedInk: "#1C1C21", SegTrack: "#E6E6EB", SegThumb: "#FFFFFF",
		TerminalSelection: "#ECEBFB", Success: "#189A58", Warning: "#B45309", Danger: "#D64545",
		ANSI: [16]string{
			"#1C1C21", "#D64545", "#1A7F45", "#B45309", "#1D4ED8", "#7C3AED", "#0E7490", "#B9B9C2",
			"#63636B", "#CE2C31", "#189A58", "#F59E0B", "#4F46E5", "#A21CAF", "#0EA5E9", "#F9F9FB",
		},
	}
}

// CurrentPalette is used both for forced dark mode and a dark system appearance.
func CurrentPalette() Palette {
	return Palette{
		Shell: "#1A1A1E", Panel: "#232327", Editor: "#1F1F23", Terminal: "#232327", Border: "#333339",
		Text: "#F4F4F6", Muted: "#9C9CA6", ControlText: "#A1A1AA", Control: "#2D2D33", ControlHover: "#36363D",
		Accent: "#A5B4FC", AccentInk: "#14142A", Hover: "#AEBBFC", Pressed: "#B7C3FD",
		// White at 3.5% over Shell, then white at 15% over the track.
		Selected: "#36363D", SelectedInk: "#F4F4F6", SegTrack: "#222226", SegThumb: "#434347",
		TerminalSelection: "#33345A", Success: "#6FD99B", Warning: "#F2B544", Danger: "#F28B82",
		ANSI: [16]string{
			"#1A1A1E", "#F28B82", "#98D8A4", "#F2B544", "#93C5FD", "#C4B5FD", "#67E8F9", "#B9B9C1",
			"#90909A", "#FF9592", "#6FD99B", "#FCD34D", "#A5B4FC", "#F0ABFC", "#7DD3FC", "#F4F4F6",
		},
	}
}

// Accent is one accent color offered in settings. ID is what settings.json
// stores; Light and Dark are the #RRGGBB the accent shows in each appearance.
type Accent struct {
	ID, Label   string
	Light, Dark string
}

// DefaultAccent is the palette's own accent. Accents lists the choices in
// the order settings shows them, the default first.
const DefaultAccent = "indigo"

var Accents = []Accent{
	{DefaultAccent, "靛蓝", "#4F46E5", "#A5B4FC"},
	{"blue", "蓝色", "#1D4ED8", "#93C5FD"},
	{"cyan", "青色", "#0E7490", "#67E8F9"},
	{"green", "绿色", "#1A7F45", "#6FD99B"},
	{"amber", "琥珀", "#B45309", "#F2B544"},
	{"red", "红色", "#C62828", "#F28B82"},
	{"purple", "紫色", "#7C3AED", "#C4B5FD"},
	{"pink", "玫红", "#A21CAF", "#F0ABFC"},
}

func FindAccent(id string) (Accent, bool) {
	for _, a := range Accents {
		if a.ID == id {
			return a, true
		}
	}
	return Accent{}, false
}

// WithAccent returns p with its accent, ink, hover, pressed and selection
// roles derived from the accent as it shows in this appearance. The default
// accent, like an unknown id, keeps p's own tuned values.
func (p Palette) WithAccent(id string, dark bool) Palette {
	a, ok := FindAccent(id)
	if !ok || a.ID == DefaultAccent {
		return p
	}
	base := a.Light
	if dark {
		base = a.Dark
	}
	p.Accent = base
	p.AccentInk = "#FFFFFF"
	if lightness(base) > 0.6 {
		p.AccentInk = "#14142A"
	}
	// Hover and pressed step away from the accent the way the palette's own
	// do: toward black on light, toward white on dark.
	away := "#000000"
	if dark {
		away = "#FFFFFF"
	}
	p.Hover, p.Pressed = mixHex(base, away, .1), mixHex(base, away, .2)
	p.TerminalSelection = mixHex(base, p.Panel, .2)
	if !dark {
		p.TerminalSelection = mixHex(base, "#FFFFFF", .11)
	}
	return p
}

func channels(hex string) (r, g, b float64) {
	n, _ := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 24)
	return float64(n >> 16 & 255), float64(n >> 8 & 255), float64(n & 255)
}

// lightness is perceived luminance from 0 to 1, which decides the ink.
func lightness(hex string) float64 {
	r, g, b := channels(hex)
	return (0.299*r + 0.587*g + 0.114*b) / 255
}

func mixHex(from, to string, amount float64) string {
	fr, fg, fb := channels(from)
	tr, tg, tb := channels(to)
	channel := func(f, t float64) uint8 { return uint8(math.Round(f*(1-amount) + t*amount)) }
	return fmt.Sprintf("#%02X%02X%02X", channel(fr, tr), channel(fg, tg), channel(fb, tb))
}
