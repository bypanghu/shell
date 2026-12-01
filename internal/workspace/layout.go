package workspace

import "github.com/nsgo-dev/nsgo/core"

func framed(p palette) core.Style {
	return core.Style{Background: p.surface, CornerRadius: appCornerRadius, BorderWidth: 1, BorderColor: p.border}
}

func (w *workspace) layout(cx *core.Scope) core.Node {
	return core.View{Style: core.Style{FlexGrow: 1, Direction: core.Row, Padding: core.All(4), Gap: 4, PaddingEnv: core.EnvAll(core.EnvSafeArea)}, StyleFunc: paint(cx, groundStyle), TestID: "workspace", Children: []core.Node{
		w.sidebar(),
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Gap: 6, Overflow: core.Hidden}, StyleFunc: paint(cx, func(p palette) core.Style {
			w.revision.Get()
			if w.page == "" && w.active != nil {
				return groundStyle(p)
			}
			return framed(p)
		}), Children: []core.Node{
			core.Show{When: func() bool { w.revision.Get(); return w.page == "" }, Then: w.sessionStrip},
			core.Dynamic(func(*core.Scope) core.Node {
				w.revision.Get()
				switch w.page {
				case "profiles":
					return core.Func(w.profiles)
				case "settings":
					return core.Func(w.settingsView)
				default:
					return w.console()
				}
			}),
			core.Show{When: func() bool { return w.notice.Get() != "" }, Then: func(*core.Scope) core.Node {
				return core.Text{ContentFunc: w.notice.Get, Style: core.Style{FontSize: 13, Padding: core.Symmetric(10, 14)}, StyleFunc: roundedPaint(cx, func(p palette) core.Style { return core.Style{Color: p.ink, Background: p.control} })}
			}},
		}},
	}}
}
