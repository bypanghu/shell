package workspace

import (
	"strconv"
	"strings"

	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/fonts"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

func (w *workspace) openSettings() {
	win := desktop.OpenWindow(w.cx, desktop.WindowOptions{Title: "设置", Key: "preferences", Width: 560, Height: 540, Parent: desktop.CurrentWindow(w.cx), Constraints: core.WindowConstraints{MinWidth: 420, MinHeight: 420}}, w.settingsView)
	if win == nil {
		w.show("settings")
	}
}

// Keep only editable preferences in the draft. Saving a settings window must
// not replace host edits made in the main window while it was open.
type preferences struct {
	radius                                                  int
	mode, font, size                                        string
	copyOnSelect, rightClickPaste, lineNumbers, cursorBlink bool
	cursorStyle                                             string
	lightTheme, darkTheme                                   config.TerminalTheme
}

func (w *workspace) prefs() preferences {
	s := w.settings
	return preferences{radius: s.CornerRadius, mode: s.Appearance, font: s.Font, size: strconv.Itoa(s.Size),
		copyOnSelect: s.CopyOnSelect, rightClickPaste: s.RightClickPaste, lineNumbers: s.LineNumbers,
		cursorBlink: s.CursorBlink, cursorStyle: s.CursorStyle, lightTheme: s.LightTheme, darkTheme: s.DarkTheme}
}

type draftSettings struct{ *core.Signal[preferences] }

func (d draftSettings) edit(f func(*preferences)) {
	d.Update(func(v preferences) preferences { f(&v); return v })
}

func (w *workspace) settingsView(cx *core.Scope) core.Node {
	w.bindAccent(cx)
	saved := core.NewSignal(cx, w.prefs())
	draft := draftSettings{core.NewSignal(cx, saved.GetUntracked())}
	notice := core.NewSignal(cx, "")
	themeEditor := newThemeEditor(cx, cx.Dark(), w.settings.CustomThemes)
	dirty := func() bool {
		return draft.Get() != saved.Get() || themeEditor.dirty()
	}
	section := core.NewSignal(cx, "general")
	names, err := fonts.Families()
	if err != nil {
		notice.Set("无法读取系统字体；将保留当前字体。")
	}
	save := func() {
		v := draft.Get()
		n, err := strconv.Atoi(strings.TrimSpace(v.size))
		if err != nil || n < 8 || n > 72 {
			notice.Set("字号必须是 8–72 之间的整数")
			return
		}
		v, library, err := themeEditor.prepare(v)
		if err != nil {
			notice.Set(err.Error())
			return
		}
		s := w.settings
		s.CustomThemes = library
		cursorChanged := v.cursorStyle != s.CursorStyle || v.cursorBlink != s.CursorBlink
		// System appearance already repaints reactively. Keep terminal
		// selection, scroll position and temporary zoom for that change.
		viewChanged := s.Font != v.font || s.Size != n || s.CopyOnSelect != v.copyOnSelect ||
			s.RightClickPaste != v.rightClickPaste || s.LineNumbers != v.lineNumbers ||
			s.LightTheme != v.lightTheme || s.DarkTheme != v.darkTheme
		s.CornerRadius = v.radius
		s.Font, s.Size, s.Appearance = v.font, n, v.mode
		s.CopyOnSelect, s.RightClickPaste, s.LineNumbers = v.copyOnSelect, v.rightClickPaste, v.lineNumbers
		s.CursorBlink, s.CursorStyle, s.LightTheme, s.DarkTheme = v.cursorBlink, v.cursorStyle, v.lightTheme, v.darkTheme
		if !w.persist(s) {
			notice.Set(w.notice.Get())
			return
		}
		if cursorChanged {
			w.applyCursorPreferences()
		}
		cx.SetAppearance(appearance(s.Appearance))
		w.radius.Set(core.Points(s.CornerRadius))
		cx.Batch(func() { saved.Set(w.prefs()); draft.Set(w.prefs()); themeEditor.applied(library); notice.Set("") })
		if viewChanged && w.page == "" {
			w.refresh()
		}
	}
	reset := func() {
		cx.Batch(func() { draft.Set(saved.Get()); themeEditor.reset(); notice.Set("") })
	}
	actions := core.Show{When: dirty, Then: func(*core.Scope) core.Node {
		return row(spacer(), button("取消保存", reset), w.primaryButton("保存并应用", save))
	}, Else: func(*core.Scope) core.Node {
		return row(spacer(), base.Button{
			Label: "保存", Disabled: func() bool { return true },
			Style: core.Style{Padding: core.Symmetric(8, 14), MinHeight: core.Pt(34), JustifyContent: core.JustifyCenter},
			StyleFunc: roundedPaint(cx, func(p palette) core.Style {
				return core.Style{Background: p.control, Opacity: core.Alpha(0.6)}
			}),
			Children: []core.Node{hint("保存")},
		})
	}}
	return core.View{TestID: "preferences", Style: fill, StyleFunc: paint(cx, groundStyle), Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Edges{Top: 14, Right: 24, Bottom: 8, Left: 24}, Gap: 8}, Children: []core.Node{
			core.Text{Content: "设置", Style: core.Style{FontSize: 22, FontWeight: core.FontWeightSemibold}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })},
			ui.Tabs[string]{Variant: ui.TabsUnderline, Label: "设置分类", TestID: "settings-sections", Value: section.Get, OnChange: section.Set, Options: []ui.Option[string]{{Value: "general", Label: "外观与字体"}, {Value: "terminal", Label: "终端行为"}, {Value: "theme", Label: "终端主题"}}},
		}},
		core.Dynamic(func(sc *core.Scope) core.Node {
			var items []core.Node
			switch section.Get() {
			case "terminal":
				items = terminalPreferences(sc, draft)
			case "theme":
				items = themePreferences(sc, draft, themeEditor, notice)
			default:
				items = generalPreferences(sc, draft, names)
			}
			return core.Scroll{Style: fill, Children: []core.Node{core.View{Style: core.Style{Padding: core.Symmetric(8, 24), Gap: 12}, Children: items}}}
		}),
		core.Show{When: func() bool { return notice.Get() != "" }, Then: func(*core.Scope) core.Node {
			return core.Text{ContentFunc: notice.Get, Style: core.Style{FontSize: 13, Margin: core.Symmetric(4, 24)}, StyleFunc: paint(cx, mutedStyle)}
		}}, actions}}
}

func prefGroup(cx *core.Scope, children ...core.Node) core.Node {
	return core.View{
		Style:     core.Style{Padding: core.All(16), Gap: 12},
		StyleFunc: roundedPaint(cx, surfaceStyle),
		Children:  children,
	}
}

func generalPreferences(cx *core.Scope, d draftSettings, names []string) []core.Node {
	options := make([]ui.Option[string], 0, len(names))
	for _, name := range names {
		options = append(options, ui.Option[string]{Value: name, Label: name})
	}
	fontPicker := ui.Select[string]{Label: "字体名称", TestID: "font-picker", Searchable: true, SearchPlaceholder: "搜索系统字体", Empty: "没有匹配的字体", Placeholder: d.GetUntracked().font + "（不可用）", Options: options, Value: func() string { return d.Get().font }, OnChange: func(font string) { d.edit(func(v *preferences) { v.font = font }) }, Style: core.Style{Width: core.Pct(100)}}
	modePicker := ui.Select[string]{Label: "窗口外观", TestID: "theme-picker", Options: []ui.Option[string]{{Value: "system", Label: "跟随系统"}, {Value: "light", Label: "浅色"}, {Value: "dark", Label: "深色"}}, Value: func() string { return d.Get().mode }, OnChange: func(mode string) { d.edit(func(v *preferences) { v.mode = mode }) }}
	sizeField := core.Input{
		Label: "字号（pt）", TestID: "font-size",
		Value:    func() string { return d.Get().size },
		OnChange: func(s string) { d.edit(func(v *preferences) { v.size = s }) },
		Style:    core.Style{FontSize: 14, MinHeight: core.Pt(36), Padding: core.Symmetric(8, 12)},
		StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			return core.Style{Background: p.control, Color: p.ink, FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: -2, OutlineColor: appAccent}}
		}),
	}
	return []core.Node{
		prefGroup(cx, sectionHeading(cx, "窗口外观"), modePicker, radiusPicker(cx, d)),
		prefGroup(cx, sectionHeading(cx, "终端字体"), fontPicker, text("字号（pt）", 13), sizeField),
		core.Func(updatePreferences),
	}
}

func sectionHeading(cx *core.Scope, label string) core.Node {
	return core.Text{Content: label, Style: core.Style{FontSize: 15, FontWeight: core.FontWeightSemibold}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })}
}
