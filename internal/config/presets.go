package config

// Use baby-blue for chrome, cursor and blue/neutral cells; retain distinct
// ANSI reds, greens and yellows so shell and application output stays meaningful.
var lightPresets = [...]TerminalTheme{
	{
		Name: BabyBlueName, Background: BabyBlue50, Foreground: BabyBlue900, Cursor: BabyBlue700, Selection: BabyBlue200,
		Palette: [16]string{
			BabyBlue900, "#AF2638", "#157049", "#86610F", BabyBlue700, "#8B3794", "#086B78", "#D6DFEB",
			"#506077", "#C52942", "#228453", "#976F15", BabyBlue600, "#98479F", "#177C8A", "#FFFFFF",
		},
	},
	{
		Name: "Solarized Light", Background: "#FDF6E3", Foreground: "#586E75", Cursor: "#586E75", Selection: "#DAD4C1",
		Palette: [16]string{
			"#073642", "#DC322F", "#859900", "#B58900", "#268BD2", "#D33682", "#2AA198", "#EEE8D5",
			"#002B36", "#CB4B16", "#586E75", "#657B83", "#839496", "#6C71C4", "#93A1A1", "#FDF6E3",
		},
	},
}

var darkPresets = [...]TerminalTheme{
	{
		Name: BabyBlueName, Background: BabyBlue900, Foreground: BabyBlue50, Cursor: BabyBlue300, Selection: BabyBlue800,
		Palette: [16]string{
			"#101A38", "#FF8794", "#76D5A5", "#E7C47B", BabyBlue400, "#D9A1EF", "#73D4DD", BabyBlue100,
			"#7689AD", "#FFAFB7", "#A4EDC6", "#FFE4A6", BabyBlue300, "#EAC2FA", "#A5EFF6", BabyBlue50,
		},
	},
	{
		Name: "Solarized Dark", Background: "#002B36", Foreground: "#839496", Cursor: "#93A1A1", Selection: "#214B55",
		Palette: [16]string{
			"#073642", "#DC322F", "#859900", "#B58900", "#268BD2", "#D33682", "#2AA198", "#EEE8D5",
			"#002B36", "#CB4B16", "#586E75", "#657B83", "#839496", "#6C71C4", "#93A1A1", "#FDF6E3",
		},
	},
}

// ThemePresets returns an independent copy of the presets for this mode.
// The mode's default is first.
func ThemePresets(dark bool) []TerminalTheme {
	if dark {
		return append([]TerminalTheme(nil), darkPresets[:]...)
	}
	return append([]TerminalTheme(nil), lightPresets[:]...)
}
