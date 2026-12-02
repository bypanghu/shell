package workspace

import (
	"cyros.com/shell/assets"
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// The header stays mounted when switching between the console and the host list.
func (w *workspace) header(cx *core.Scope) core.Node {
	action := func(id, label string, icon func() *core.SVG, selected func() bool, run func()) core.Node {
		return base.Button{TestID: id, Label: label, Selected: selected, Tooltip: chromeTip(cx, label, nil), OnPress: func(core.PressEvent) { run() },
			Style:     core.Style{Width: core.Pt(32), Height: core.Pt(32), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			StyleFunc: chromeButtonPaint(cx, selected), Children: []core.Node{ui.Icon(icon, 16, chromeInk(cx, selected))}}
	}
	// The gear stays lit while its page is showing; the page indicator only
	// follows the two workspaces, so it hides on settings.
	onSettings := func() bool { w.revision.Get(); return w.page == "settings" }
	return core.View{TestID: "workspace-header", Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pt(WindowChromeHeight), Padding: core.Symmetric(0, 16), FlexShrink: 0, Gap: 6},
		StyleFunc: paint(cx, groundStyle), Children: []core.Node{
			windowControls(cx),
			core.Image{TestID: "app-icon", ElementsHidden: true, Source: core.ImageSource{Data: assets.HeaderIcon}, Style: core.Style{Width: core.Pt(24), Height: core.Pt(24), Margin: core.Symmetric(0, 6)}},
			w.headerNavigation(cx),
			windowDragArea(cx), action("new-session", "新建本地会话", lucide.Plus, nil, w.openLocal), action("settings", "设置", lucide.Settings, onSettings, w.openSettings),
		}}
}

func chromeButtonPaint(cx *core.Scope, selected func() bool) func() core.Style {
	return roundedPaint(cx, func(p palette) core.Style {
		style := core.Style{Hover: &core.Style{Background: p.control}, Active: &core.Style{Background: ui.Mix(p.control, p.ink, .1)},
			FocusVisible: focusRing(p), Transition: controlMotion(cx)}
		if selected != nil && selected() {
			style.Background = p.selected
			style.Hover = &core.Style{Background: ui.Mix(p.selected, p.accent, .08)}
			style.Active = &core.Style{Background: ui.Mix(p.selected, p.accent, .17)}
		}
		return style
	})
}

func chromeInk(cx *core.Scope, selected func() bool) func() core.Color {
	return func() core.Color {
		p := paletteFor(cx)
		if selected != nil && selected() {
			return p.selectedInk
		}
		return p.controlText
	}
}

func chromeTip(cx *core.Scope, text string, content func() string) core.Node {
	return core.Text{Content: text, ContentFunc: content, MaxLines: 2, Style: core.Style{MaxWidth: core.Pt(300), FontSize: config.FontSize, Padding: core.Symmetric(5, 8), CornerRadius: appCornerRadius, BorderWidth: 1}, StyleFunc: paint(cx, func(p palette) core.Style {
		return core.Style{Color: p.ink, Background: p.surface, BorderColor: p.border}
	})}
}
