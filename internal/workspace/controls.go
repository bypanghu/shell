package workspace

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

var fill = core.Style{FlexGrow: 1, FlexShrink: 1}

func text(s string) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		return core.Text{Content: s, Style: core.Style{FlexShrink: 1}, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })}
	})
}
func hint(s string) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		return core.Text{Content: s, StyleFunc: paint(cx, mutedStyle)}
	})
}
func button(s string, do func()) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		return base.Button{Label: s, OnPress: func(core.PressEvent) { do() }, Style: core.Style{Padding: core.Symmetric(7, 14), MinHeight: core.Pt(34), JustifyContent: core.JustifyCenter}, StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			return core.Style{Background: p.control, Hover: &core.Style{Background: ui.Mix(p.control, p.ink, .06)},
				Active: &core.Style{Background: ui.Mix(p.control, p.ink, .13)}, FocusVisible: focusRing(p), Transition: controlMotion(cx)}
		}), Children: []core.Node{text(s)}}
	})
}
func spacer() core.Node { return core.View{Style: fill} }
func row(items ...core.Node) core.Node {
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Padding: core.Symmetric(10, 24), Gap: 8}, Children: items}
}
func panel(title string, items ...core.Node) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		heading := core.Text{Content: title, Role: core.RoleHeader, AccessibilityLevel: func() int { return 1 },
			Style:     core.Style{FontWeight: core.FontWeightSemibold},
			StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.ink} })}
		return core.Scroll{Style: fill, StyleFunc: paint(cx, framed), Children: []core.Node{
			core.View{Style: core.Style{Padding: core.All(24), Gap: 12}, Children: append([]core.Node{heading}, items...)},
		}}
	})
}
