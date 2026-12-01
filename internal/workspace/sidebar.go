package workspace

import (
	"cyros.com/shell/assets"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const railWidth = 44

func (w *workspace) sidebar() core.Node {
	page := func() string { w.revision.Get(); return w.page }
	return core.View{TestID: "sidebar", Style: core.Style{Width: core.Pt(railWidth), FlexShrink: 0, Gap: 6, AlignItems: core.AlignCenter}, Children: []core.Node{
		base.Button{TestID: "shell-home", Label: "返回终端", Tooltip: chromeTip(w.cx, "返回终端", nil), OnPress: func(core.PressEvent) {
			if w.page != "" {
				w.show("")
			}
		}, Style: railItemStyle, StyleFunc: roundedPaint(w.cx, func(p palette) core.Style {
			return core.Style{Hover: &core.Style{Background: p.control}, Active: &core.Style{Background: activeFill(w.cx)}}
		}), Children: []core.Node{core.Image{TestID: "app-icon", ElementsHidden: true, Source: core.ImageSource{Data: assets.HeaderIcon}, Style: core.Style{Width: core.Pt(30), Height: core.Pt(30)}}}},
		w.railButton("new-session", "新建本地会话", lucide.Plus, nil, w.openLocal),
		spacer(),
		w.railButton("hosts", "主机", lucide.Server, func() bool { p := page(); return p == "profiles" }, func() { w.show("profiles") }),
		w.railButton("settings", "设置", lucide.Settings, func() bool { return page() == "settings" }, w.openSettings),
	}}
}

var railItemStyle = core.Style{Width: core.Pt(36), Height: core.Pt(36), FlexShrink: 0,
	AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}

func (w *workspace) railButton(id, label string, icon func() *core.SVG, selected func() bool, press func()) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		ink := func() core.Color {
			return paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })().Color
		}
		look := roundedPaint(cx, func(p palette) core.Style {
			return core.Style{Hover: &core.Style{Background: p.control}, Active: &core.Style{Background: activeFill(cx)},
				Selected: &core.Style{Background: activeFill(cx)}, FocusVisible: ui.FocusRing(cx, -1)}
		})
		if id == "new-session" {
			ink = func() core.Color { return appAccentInk }
			look = func() core.Style {
				return core.Style{CornerRadius: cx.Theme().Radius, Background: appAccent, Hover: &core.Style{Background: appAccentHover}, Active: &core.Style{Background: appAccentPressed},
					FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: -3, OutlineColor: appAccentInk}}
			}
		}
		return base.Button{Label: label, TestID: id, Tooltip: chromeTip(cx, label, nil), Selected: selected,
			OnPress: func(core.PressEvent) { press() }, Style: railItemStyle, StyleFunc: look,
			Children: []core.Node{ui.Icon(icon, 17, ink)}}
	})
}

func chromeTip(cx *core.Scope, text string, content func() string) core.Node {
	return core.Text{Content: text, ContentFunc: content, MaxLines: 2,
		Style: core.Style{MaxWidth: core.Pt(300), FontSize: 12, Padding: core.Symmetric(5, 8), CornerRadius: 6, BorderWidth: 1},
		StyleFunc: paint(cx, func(p palette) core.Style {
			return core.Style{Color: p.ink, Background: p.surface, BorderColor: p.border}
		})}
}
