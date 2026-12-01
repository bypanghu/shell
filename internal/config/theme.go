package config

// Palette defines one built-in appearance. All colors use #RRGGBB.
// ANSI holds the normal eight terminal colors, then their bright variants.
type Palette struct {
	Shell, Panel, Terminal, Border string
	Text, Muted, Gold, ActiveInk   string
	Control, Selected              string
	GoldHover, GoldPressed         string
	TerminalSelection              string
	ANSI                           [16]string
}

// LightPalette shares the gold action colors with the dark appearance but
// uses darker ANSI inks and a darker cursor for a light terminal canvas.
func LightPalette() Palette {
	p := CurrentPalette()
	p.Shell, p.Panel, p.Terminal, p.Border = "#F5F7F9", "#FFFFFF", "#F5F7F9", "#DEE0E1"
	p.Text, p.Muted, p.Control, p.Selected = "#252A23", "#535C50", "#F1F3EE", "#DFE4DA"
	p.TerminalSelection = "#E5D797"
	p.ANSI = [16]string{
		"#252A23", "#9C3933", "#406527", "#805D12", "#305F99", "#864578", "#266C69", "#CDD1C7",
		"#60695C", "#AE4240", "#487333", "#906818", "#3869AB", "#914F87", "#277B76", "#F9FAF6",
	}
	return p
}

// CurrentPalette returns the original dark palette.
func CurrentPalette() Palette {
	const gold = "#FFDA4D"
	return Palette{
		Shell: "#161816", Panel: "#1E201D", Terminal: "#1E201D", Border: "#4E534C",
		Text: "#D7DAD3", Muted: "#B3B9AE", Gold: gold, ActiveInk: "#211D10",
		Control: "#30342F", Selected: "#40463D",
		GoldHover: "#FFE477", GoldPressed: "#EAC13F", TerminalSelection: "#776338",
		ANSI: [16]string{
			"#302D26", "#F08B81", "#9ECE79", "#E7BD65", "#89B4E8", "#D5A5DF", "#83C8BD", "#E4DFD2",
			"#8C8679", "#FFABA3", "#BCE796", gold, "#A9CAFF", "#ECC2F4", "#A9E4DB", "#FFFDF5",
		},
	}
}
