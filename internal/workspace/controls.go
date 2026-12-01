package workspace

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

var fill = core.Style{FlexGrow: 1, FlexShrink: 1}

func text(s string, size core.Points) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		return core.Text{Content: s, Style: core.Style{FontSize: size, FlexShrink: 1}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })}
	})
}
func hint(s string) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		return core.Text{Content: s, Style: core.Style{FontSize: 13}, StyleFunc: paint(cx, mutedStyle)}
	})
}
func button(s string, do func()) core.Node { return nav(s, false, do) }
func nav(s string, active bool, do func()) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		return base.Button{Label: s, OnPress: func(core.PressEvent) { do() }, Style: core.Style{Padding: core.Symmetric(7, 14), MinHeight: core.Pt(34), JustifyContent: core.JustifyCenter}, StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			bg := p.control
			if active {
				bg = activeFill(cx)
			}
			return core.Style{Background: bg, Hover: &core.Style{Background: p.selected}, Active: &core.Style{Background: activeFill(cx)}, FocusVisible: ui.FocusRing(cx, -1)}
		}), Children: []core.Node{text(s, 14)}}
	})
}
func spacer() core.Node { return core.View{Style: fill} }
func row(items ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(10, 24), Gap: 8}, Children: items}
}
func panel(title string, items ...core.Node) core.Node {
	return core.Scroll{Style: fill, Children: []core.Node{core.View{Style: core.Style{Padding: core.All(24), Gap: 14}, Children: append([]core.Node{text(title, 22)}, items...)}}}
}
func field(label string, value *string) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Gap: 6}, Children: []core.Node{text(label, 13), core.Input{Label: label, TestID: label, DefaultValue: *value, NoAutoCorrect: true, OnChange: func(v string) { *value = v }, Style: core.Style{FontSize: 14, MinHeight: core.Pt(36), Padding: core.Symmetric(8, 12)}, StyleFunc: roundedPaint(cx, func(p palette) core.Style { return core.Style{Background: p.control, Color: p.ink, FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: -2, OutlineColor: appAccent}} })}}}
	})
}
