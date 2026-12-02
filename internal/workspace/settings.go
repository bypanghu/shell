package workspace

import (
	"strconv"
	"strings"

	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/fonts"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

// Settings is a page of the workspace, beside the console and the host list,
// so sessions keep running behind it and nothing opens a second window.
func (w *workspace) openSettings() { w.show("settings") }

// Keep only editable preferences in the draft. Saving must not replace host
// edits made in the main window while the page was open.
type preferences struct {
	appearance, accent, font, size, localShell              string
	copyOnSelect, rightClickPaste, lineNumbers, cursorBlink bool
	cursorStyle                                             string
}

func (w *workspace) prefs() preferences {
	s := w.settings
	return preferences{appearance: s.Appearance, accent: s.Accent, font: s.Font, size: strconv.Itoa(s.Size), localShell: s.LocalShell,
		copyOnSelect: s.CopyOnSelect, rightClickPaste: s.RightClickPaste, lineNumbers: s.LineNumbers,
		cursorBlink: s.CursorBlink, cursorStyle: s.CursorStyle}
}

type draftSettings struct{ *core.Signal[preferences] }

func (d draftSettings) edit(f func(*preferences)) {
	d.Update(func(v preferences) preferences { f(&v); return v })
}

func (w *workspace) settingsView(cx *core.Scope) core.Node {
	saved := core.NewSignal(cx, w.prefs())
	draft := draftSettings{core.NewSignal(cx, saved.GetUntracked())}
	messages := newMessageCenter(cx)
	const saveMessage = "preferences-save-message"
	dirty := func() bool { return draft.Get() != saved.Get() }
	section := core.NewSignal(cx, "general")
	names, err := fonts.Families()
	if err != nil {
		cx.Post(func() {
			messages.warning("preferences-fonts-message", "无法读取系统字体；将保留当前字体。")
		})
	}
	save := func() {
		v := draft.Get()
		n, err := strconv.Atoi(strings.TrimSpace(v.size))
		if err != nil || n < 8 || n > 72 {
			messages.failure(saveMessage, "字号必须是 8–72 之间的整数")
			return
		}
		s := w.settings
		cursorChanged := v.cursorStyle != s.CursorStyle || v.cursorBlink != s.CursorBlink
		accentChanged := v.accent != s.Accent
		viewChanged := s.Font != v.font || s.Size != n || s.CopyOnSelect != v.copyOnSelect ||
			s.RightClickPaste != v.rightClickPaste || s.LineNumbers != v.lineNumbers
		s.Appearance, s.Accent, s.Font, s.Size = v.appearance, v.accent, v.font, n
		s.LocalShell = v.localShell
		s.CopyOnSelect, s.RightClickPaste, s.LineNumbers = v.copyOnSelect, v.rightClickPaste, v.lineNumbers
		s.CursorBlink, s.CursorStyle = v.cursorBlink, v.cursorStyle
		if err := w.saveSettings(s); err != nil {
			messages.failure(saveMessage, "无法保存设置。"+err.Error())
			return
		}
		if cursorChanged {
			w.applyCursorPreferences()
		}
		if accentChanged {
			w.bindAccent(w.cx)
		}
		applied := w.prefs()
		cx.Batch(func() {
			w.appearance.Set(s.Appearance)
			saved.Set(applied)
			draft.Set(applied)
		})
		messages.success(saveMessage, "已保存并应用设置")
		if viewChanged && w.page == "" {
			w.refresh()
		}
	}
	reset := func() {
		draft.Set(saved.Get())
		messages.dismiss(saveMessage)
	}
	actions := core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifyEnd, Gap: 8, Padding: core.Symmetric(12, 24)},
		StyleFunc: paint(cx, func(p palette) core.Style {
			return core.Style{Background: p.surface, Borders: core.Edges{Top: 1}, BorderColor: p.border}
		}),
		Children: []core.Node{
			ui.Button{Text: "还原更改", Variant: ui.ButtonSecondary, Disabled: func() bool { return !dirty() }, OnPress: reset},
			ui.Button{Text: "保存并应用", Variant: ui.ButtonPrimary, Disabled: func() bool { return !dirty() }, OnPress: save},
		},
	}
	return core.View{TestID: "preferences", Style: fill.Merge(core.Style{FontSize: config.FontSize}), StyleFunc: paint(cx, groundStyle), Children: []core.Node{
		core.View{Style: core.Style{Padding: core.Edges{Top: 14, Right: 24, Bottom: 8, Left: 24}, Gap: 8}, Children: []core.Node{
			core.Text{Content: "设置", Style: core.Style{FontWeight: core.FontWeightSemibold}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })},
			preferenceSections(cx, section),
		}},
		core.Dynamic(func(sc *core.Scope) core.Node {
			var items []core.Node
			switch section.Get() {
			case "terminal":
				items = terminalPreferences(sc, draft)
			default:
				items = generalPreferences(sc, draft, names, messages)
			}
			return core.Scroll{Style: fill, Children: []core.Node{core.View{Style: core.Style{Padding: core.Symmetric(8, 24), Gap: 12}, Children: items}}}
		}),
		actions, messages.node(),
	}}
}

func preferenceSections(cx *core.Scope, section *core.Signal[string]) core.Node {
	tab := func(value, label string) core.Node {
		selected := func() bool { return section.Get() == value }
		return base.Tab{Label: label, Selected: selected, OnPress: func(core.PressEvent) { section.Set(value) },
			Style: core.Style{MinHeight: core.Pt(28), Padding: core.Symmetric(5, 14), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			StyleFunc: roundedPaint(cx, func(p palette) core.Style {
				if selected() {
					return core.Style{Color: p.selectedInk, FocusVisible: focusRing(p)}
				}
				return core.Style{Color: p.controlText, Hover: &core.Style{Background: p.controlHover},
					Active: &core.Style{Background: p.selected}, FocusVisible: focusRing(p)}
			}),
			Children: []core.Node{core.Text{Content: label}},
		}
	}
	return base.Tabs{Label: "设置分类", TestID: "settings-sections",
		Style:          core.Style{Direction: core.Row, AlignSelf: core.AlignStart, Padding: core.All(4), Gap: 4},
		IndicatorClass: "bg-seg-thumb",
		IndicatorStyle: core.Style{Top: core.Pt(4), Bottom: core.Pt(4), CornerRadius: appCornerRadius},
		StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			return core.Style{Background: p.segTrack, BorderWidth: 1, BorderColor: p.border}
		}),
		Children: []core.Node{tab("general", "通用"), tab("terminal", "终端行为")},
	}
}

func prefGroup(cx *core.Scope, children ...core.Node) core.Node {
	return core.View{
		Style:     core.Style{Padding: core.All(16), Gap: 12},
		StyleFunc: roundedPaint(cx, surfaceStyle),
		Children:  children,
	}
}

func generalPreferences(cx *core.Scope, d draftSettings, names []string, messages *messageCenter) []core.Node {
	appearancePicker := ui.Select[string]{
		Label: "窗口外观", TestID: "theme-picker",
		Options: []ui.Option[string]{
			{Value: config.AppearanceSystem, Label: "跟随系统"},
			{Value: config.AppearanceLight, Label: "浅色"},
			{Value: config.AppearanceDark, Label: "深色"},
		},
		Value:    func() string { return d.Get().appearance },
		OnChange: func(mode string) { d.edit(func(v *preferences) { v.appearance = mode }) },
	}
	options := make([]ui.Option[string], 0, len(names))
	for _, name := range names {
		options = append(options, ui.Option[string]{Value: name, Label: name})
	}
	fontPicker := ui.Select[string]{Label: "字体名称", TestID: "font-picker", Searchable: true, SearchPlaceholder: "搜索系统字体", Empty: "没有匹配的字体", Placeholder: d.GetUntracked().font + "（不可用）", Options: options, Value: func() string { return d.Get().font }, OnChange: func(font string) { d.edit(func(v *preferences) { v.font = font }) }, Style: core.Style{Width: core.Pct(100)}}
	sizeField := core.Input{
		Label: "字号（pt）", TestID: "font-size",
		Value:    func() string { return d.Get().size },
		OnChange: func(s string) { d.edit(func(v *preferences) { v.size = s }) },
		Style:    core.Style{MinHeight: core.Pt(36), Padding: core.Symmetric(8, 12)},
		StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			return core.Style{Background: p.control, Color: p.ink, FocusVisible: focusRing(p)}
		}),
	}
	return []core.Node{
		prefGroup(cx, sectionHeading(cx, "窗口外观"), appearancePicker, accentPreferences(cx, d)),
		prefGroup(cx, sectionHeading(cx, "终端字体"), hint("字体和字号仅应用于终端内容，不影响应用界面。"), fontPicker, text("字号（pt）"), sizeField),
		core.Func(func(cx *core.Scope) core.Node { return updatePreferences(cx, messages) }),
	}
}

func sectionHeading(cx *core.Scope, label string) core.Node {
	return core.Text{Content: label, Style: core.Style{FontWeight: core.FontWeightSemibold}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })}
}
