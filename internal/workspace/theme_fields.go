package workspace

import (
	"fmt"
	"strconv"
	"strings"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func themeFields(cx *core.Scope, current func() config.TerminalTheme, edit func(func(*config.TerminalTheme))) core.Node {
	field := func(id, label string, get func(*config.TerminalTheme) *string) core.Node {
		return core.View{Style: core.Style{Gap: 4, Width: core.Pt(0), FlexGrow: 1, FlexShrink: 1}, Children: []core.Node{
			text(label, 12),
			ui.ColorWell{Label: label, TestID: "theme-color-" + id, Picker: ui.ColorPicker{NoAlpha: true},
				Value: func() core.Color { t := current(); return parseColor(*get(&t)) },
				OnChange: func(c core.Color) {
					edit(func(t *config.TerminalTheme) { *get(t) = fmt.Sprintf("#%06X", uint32(c)>>8) })
				}},
		}}
	}
	fieldsRow := func(children ...core.Node) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, Gap: 8}, Children: children}
	}
	name := ui.Input{Label: "主题名称", TestID: "terminal-theme-name", NoAutoCorrect: true,
		Value:    func() string { return current().Name },
		OnChange: func(name string) { edit(func(t *config.TerminalTheme) { t.Name = name }) }}
	base := fieldsRow(
		field("background", "背景", func(t *config.TerminalTheme) *string { return &t.Background }),
		field("foreground", "前景", func(t *config.TerminalTheme) *string { return &t.Foreground }),
		field("cursor", "光标", func(t *config.TerminalTheme) *string { return &t.Cursor }),
		field("selection", "选区", func(t *config.TerminalTheme) *string { return &t.Selection }),
	)
	var ansi []core.Node
	for i, label := range [16]string{"黑", "红", "绿", "黄", "蓝", "品红", "青", "白", "亮黑", "亮红", "亮绿", "亮黄", "亮蓝", "亮品红", "亮青", "亮白"} {
		ansi = append(ansi, field(fmt.Sprintf("ansi-%d", i), label, func(t *config.TerminalTheme) *string { return &t.Palette[i] }))
	}
	return prefGroup(cx,
		core.View{Style: core.Style{Gap: 6}, Children: []core.Node{text("主题名称", 13), name}},
		base,
		text("ANSI 配色", 14),
		fieldsRow(ansi[:4]...), fieldsRow(ansi[4:8]...), fieldsRow(ansi[8:12]...), fieldsRow(ansi[12:]...),
	)
}

// Match the terminal's fonts and ANSI colors without needing a live process.
func themePreview(cx *core.Scope, t config.TerminalTheme, v preferences) core.Node {
	size, err := strconv.Atoi(strings.TrimSpace(v.size))
	if err != nil || size < 8 || size > 72 {
		size = 14
	}
	ink := func(s, color string) core.Node {
		return core.Text{Content: s, MaxLines: 1, Style: core.Style{FontSize: core.Points(size), FontFamily: v.font, Color: parseColor(color)}}
	}
	line := func(items ...core.Node) core.Node {
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Overflow: core.Hidden}, Children: items}
	}
	selection := core.View{Style: core.Style{Background: parseColor(t.Selection)}, Children: []core.Node{ink("notes.txt", t.Foreground)}}
	cursor := "█"
	if v.cursorStyle == config.CursorUnderline {
		cursor = "▁"
	} else if v.cursorStyle == config.CursorBar {
		cursor = "▏"
	}
	colors := make([]core.Node, 0, len(t.Palette))
	for i, c := range t.Palette {
		colors = append(colors, core.View{TestID: fmt.Sprintf("terminal-theme-preview-ansi-%d", i), Style: core.Style{FlexGrow: 1, Height: core.Pt(6), Background: parseColor(c)}})
	}
	return core.View{TestID: "terminal-theme-preview", Label: "终端配色预览", Style: core.Style{Padding: core.All(14), Gap: 6, CornerRadius: 8, Background: parseColor(t.Background)}, Children: []core.Node{
		line(ink("~ % ", t.Palette[2]), ink("ls", t.Foreground)),
		line(ink("Documents/  ", t.Palette[4]), selection),
		line(ink("~ % ", t.Palette[2]), ink(cursor, t.Cursor)),
		line(colors...),
	}}
}
