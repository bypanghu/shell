package workspace

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	sessionTabWidth  core.Points = 142
	sessionTabHeight core.Points = 26
	sessionTabGap    core.Points = 4
	headerPadding    core.Points = 4
)

func (w *workspace) sessionStrip(cx *core.Scope) core.Node {
	width := core.NewSignal(cx, core.Points(0))
	menuTarget := core.NewSignal(cx, (*session)(nil))
	listWidth := func() core.Points {
		n := len(w.sessions.Get())
		return core.Points(n)*sessionTabWidth + core.Points(max(0, n-1))*sessionTabGap
	}
	return core.View{TestID: "session-strip", OnLayout: func(b core.Bounds) { width.Set(b.Size.Width) },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexShrink: 0,
			Height: core.Pt(32), Padding: core.Symmetric(0, headerPadding), Gap: sessionTabGap, Overflow: core.Hidden},
		StyleFunc: roundedPaint(cx, func(p palette) core.Style { return core.Style{Background: p.ground} }),
		Children: []core.Node{
			core.Scroll{TestID: "session-scroll", Horizontal: true, HideIndicator: true,
				Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Height: core.Pt(sessionTabHeight)},
				Children: []core.Node{base.Tabs{TestID: "session-tabs", Label: "打开的会话",
					Style:     core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: sessionTabGap, Height: core.Pt(sessionTabHeight)},
					StyleFunc: func() core.Style { return core.Style{Width: core.Pt(listWidth())} },
					Children: []core.Node{core.Each(w.sessions.Get, func(s *session) int { return s.id },
						func(cx *core.Scope, item func() *session, _ func() int) core.Node {
							return w.sessionTab(cx, item(), width.Get, menuTarget)
						})},
				}},
			},
			core.Show{When: func() bool {
				return width.Get() > 0 && listWidth() > width.Get()-2*headerPadding
			}, Then: func(*core.Scope) core.Node {
				return ui.Menu{Label: "显示所有会话", TestID: "session-overflow", Align: core.AlignEnd, MaxHeight: 320,
					Trigger: ui.Button{Variant: ui.ButtonGhost, Icon: lucide.ChevronDown, Style: core.Style{Width: core.Pt(30), Height: core.Pt(30)}},
					Children: []core.Node{core.Each(w.sessions.Get, func(s *session) int { return s.id },
						func(_ *core.Scope, item func() *session, _ func() int) core.Node {
							s := item()
							return ui.MenuItem{TestID: fmt.Sprintf("session-menu-%d", s.id), TextFunc: s.tabLabel,
								Checked: func() bool { w.revision.Get(); return w.active == s }, OnSelect: func() { w.selectSession(s) }}
						})},
				}
			}},
		},
	}
}

func (s *session) tabLabel() string {
	label := fmt.Sprintf("%d · %s", s.id, s.name)
	if status := s.status.Get(); status != "" {
		return label + " · " + status
	}
	return label
}

func (w *workspace) sessionTab(cx *core.Scope, s *session, width func() core.Points, menuTarget *core.Signal[*session]) core.Node {
	selected := func() bool { w.revision.Get(); return w.active == s && w.page == "" }
	var frame core.Ref
	cx.Effect(func() {
		if selected() && width() > 0 {
			frame.Reveal(core.RevealOptions{})
		}
	})
	label := fmt.Sprintf("%d · %s", s.id, s.name)
	closeLabel := "关闭会话 " + label
	fg := func(p palette) core.Color {
		if selected() {
			return appAccentInk
		}
		return p.muted
	}
	color := func() core.Color {
		return paint(cx, func(p palette) core.Style { return core.Style{Color: fg(p)} })().Color
	}
	face := core.View{Ref: &frame, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter,
		Width: core.Pt(sessionTabWidth), Height: core.Pt(sessionTabHeight), FlexShrink: 0},
		StyleFunc: paint(cx, func(p palette) core.Style {
			if selected() {
				return core.Style{CornerRadius: appCornerRadius, Background: appAccent}
			}
			return core.Style{CornerRadius: appCornerRadius, Hover: &core.Style{Background: p.selected}}
		}),
		Children: []core.Node{
			base.Tab{TestID: fmt.Sprintf("session-tab-%d", s.id), LabelFunc: s.tabLabel, Selected: selected,
				Tooltip: chromeTip(cx, "", s.tabLabel), OnPress: func(core.PressEvent) { w.selectSession(s) },
				Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Height: core.Pt(sessionTabHeight), FlexGrow: 1,
					FlexShrink: 1, MinWidth: core.Pt(0), Padding: core.Edges{Left: 8, Right: 3}, Gap: 5},
				StyleFunc: func() core.Style {
					return core.Style{CornerRadius: cx.Theme().Radius, FocusVisible: ui.FocusRing(cx, -1)}
				},
				Children: []core.Node{
					core.Show{When: func() bool { return s.status.Get() == "" }, Then: func(*core.Scope) core.Node {
						return ui.Icon(lucide.Terminal, 14, color)
					}, Else: func(*core.Scope) core.Node { return ui.Icon(lucide.CircleStop, 14, color) }},
					core.Text{Content: label, MaxLines: 1, Style: core.Style{FontSize: 13, FlexShrink: 1, MinWidth: core.Pt(0)},
						StyleFunc: func() core.Style { return core.Style{Color: color()} }},
				},
			},
			core.Show{When: selected, Then: func(*core.Scope) core.Node {
				return base.Button{TestID: fmt.Sprintf("session-close-%d", s.id), Label: closeLabel, Tooltip: chromeTip(cx, closeLabel, nil),
					OnPress: func(core.PressEvent) { w.closeSession(s) },
					Style: core.Style{Width: core.Pt(25), Height: core.Pt(26), Margin: core.Edges{Right: 2},
						FlexShrink: 0, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
					StyleFunc: roundedPaint(cx, func(p palette) core.Style {
						return core.Style{Hover: &core.Style{Background: appAccentHover}, Active: &core.Style{Background: appAccentPressed}, FocusVisible: &core.Style{OutlineWidth: 2, OutlineOffset: -2, OutlineColor: appAccentInk}}
					}),
					Children: []core.Node{ui.Icon(lucide.X, 13, color)},
				}
			}},
		},
	}
	return w.tabContextMenu(cx, s, face, menuTarget)
}
