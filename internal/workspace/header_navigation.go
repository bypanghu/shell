package workspace

import (
	"time"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func (w *workspace) headerNavigation(cx *core.Scope) core.Node {
	const height = 30
	var home, hosts core.Ref
	current := func() *core.Ref {
		w.revision.Get()
		switch w.page {
		case "":
			return &home
		case "profiles":
			return &hosts
		}
		return nil
	}
	// Follow tracks the laid-out button, so neither the slide nor its width depends on the label's font metrics.
	indicator := core.View{TestID: "header-page-indicator", PointerEvents: core.PointerEventsNone,
		AccessibilityElementsHidden: func() bool { return true }, Follow: current,
		FollowTransition: &core.LayoutTransition{Curve: core.LayoutSpring, Response: 180 * time.Millisecond, DampingRatio: 1},
		Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Height: core.Pt(height), CornerRadius: appCornerRadius, BorderWidth: 1,
			Shadows: []core.BoxShadow{ui.Shadow(0, 1, 2, 0, ui.Black(.1))}},
		StyleFunc: paint(cx, func(p palette) core.Style {
			if current() == nil {
				return core.Style{Display: core.DisplayNone}
			}
			return core.Style{Background: p.surface, BorderColor: p.border}
		})}
	button := func(ref *core.Ref, id, label, page string) core.Node {
		selected := func() bool { return current() == ref }
		ink := chromeInk(cx, selected)
		return base.Button{TestID: id, Ref: ref, Label: label, Selected: selected,
			OnPress: func(core.PressEvent) {
				if w.page != page {
					w.show(page)
				}
			},
			Style: core.Style{Height: core.Pt(height), Padding: core.Symmetric(0, 13), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			StyleFunc: roundedPaint(cx, func(p palette) core.Style {
				return core.Style{FocusVisible: focusRing(p)}
			}), Children: []core.Node{core.Text{Content: label, Style: core.Style{FontSize: config.FontSize}, StyleFunc: func() core.Style { return core.Style{Color: ink()} }}}}
	}
	return core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: []core.Node{
		indicator, button(&home, "shell-home", "终端", ""), button(&hosts, "hosts", "主机", "profiles"),
	}}
}
