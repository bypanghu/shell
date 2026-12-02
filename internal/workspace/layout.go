package workspace

import (
	"time"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
)

const workspaceInset = 14

func framed(p palette) core.Style {
	return core.Style{Background: p.surface, CornerRadius: appCornerRadius, BorderWidth: 1, BorderColor: p.border}
}

func (w *workspace) layout(cx *core.Scope) core.Node {
	page := func() string { w.revision.Get(); return w.page }
	return core.View{TestID: "workspace", Style: core.Style{FlexGrow: 1, Direction: core.Column,
		PaddingEnv: core.EnvAll(core.EnvSafeArea)},
		StyleFunc: paint(cx, groundStyle), Children: []core.Node{
			w.header(cx),
			core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0), FontSize: config.FontSize, Margin: core.Edges{Left: workspaceInset, Right: workspaceInset, Bottom: workspaceInset}}, Children: []core.Node{
				core.Show{When: func() bool { return page() == "" }, Then: func(*core.Scope) core.Node {
					return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(0), Overflow: core.Hidden}, StyleFunc: paint(cx, framed), Children: []core.Node{
						core.Func(w.sessionStrip),
						core.Dynamic(func(*core.Scope) core.Node {
							w.revision.Get()
							return w.console()
						}),
					}}
				}},
				// Only auxiliary pages fade. Terminal views switch immediately, without a
				// duplicate emulator or an animated change to its size or opacity.
				core.PresenceOf[string]{Key: page, MaxLeaving: 1, Content: func(cx *core.Scope, key string) core.Node {
					switch key {
					case "profiles":
						return workspacePage(cx, core.Func(w.profiles))
					case "settings":
						return workspacePage(cx, core.Func(w.settingsView))
					default:
						return nil
					}
				}},
			}},
			w.messages.node(),
		}}
}

func workspacePage(cx *core.Scope, content core.Node) core.Node {
	style := core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0), Overflow: core.Hidden}
	if !core.Untracked(cx, cx.Env().ReduceMotion) {
		in := core.FadeIn.Spec()
		in.Timing.Duration = 130 * time.Millisecond
		motion := core.NewMotion(cx, &in)
		style.Animated = motion.Style()
		out := core.FadeOut.Spec()
		out.Timing.Duration = 100 * time.Millisecond
		cx.OnExit(func(done func()) {
			if core.Untracked(cx, cx.Env().ReduceMotion) {
				done()
				return
			}
			motion.Play(out, func(bool) { done() })
		})
	}
	leaving := func() bool { return !cx.Present() }
	return core.View{Style: style, Disabled: leaving, AccessibilityElementsHidden: leaving,
		StyleFunc: paint(cx, func(p palette) core.Style {
			style := framed(p)
			if leaving() {
				style.PointerEvents = core.PointerEventsNone
			}
			return style
		}), Children: []core.Node{content}}
}
