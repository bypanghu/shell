package workspace

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	sessionTabMaxWidth core.Points = 160
	sessionTabHeight   core.Points = 26
	sessionTabGap      core.Points = 8
	sessionFocusGap    core.Points = 4
	sessionStripSize   core.Points = 40
	headerPadding      core.Points = 5
)

func (w *workspace) sessionStrip(cx *core.Scope) core.Node {
	width := core.NewSignal(cx, core.Points(0))
	menuTarget := core.NewSignal(cx, (*session)(nil))
	listWidth := core.NewSignal(cx, core.Points(0))
	overflows := core.NewMemo(cx, func() bool {
		return width.Get() > 0 && listWidth.Get() > width.Get()-2*headerPadding
	})
	return core.View{TestID: "session-strip", OnLayout: func(b core.Bounds) { width.Set(b.Size.Width) },
		Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexShrink: 0,
			Height: core.Pt(sessionStripSize), Padding: core.Symmetric(0, headerPadding), Gap: sessionTabGap},
		StyleFunc: paint(cx, func(p palette) core.Style {
			return core.Style{Background: p.surface, Borders: core.Edges{Bottom: 1}, BorderColor: p.border}
		}), Children: []core.Node{
			core.Scroll{TestID: "session-scroll", Horizontal: true, HideIndicator: true,
				Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Height: core.Pt(sessionTabHeight + 2*sessionFocusGap)},
				Children: []core.Node{base.Tabs{TestID: "session-tabs", Label: "打开的会话",
					Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: sessionTabGap,
						Height: core.Pt(sessionTabHeight + 2*sessionFocusGap), Padding: core.Symmetric(0, sessionFocusGap)},
					OnLayout: func(b core.Bounds) { listWidth.Set(b.Size.Width) },
					Children: []core.Node{core.Each(w.sessions.Get, func(s *session) int { return s.id },
						func(cx *core.Scope, item func() *session, _ func() int) core.Node {
							return w.sessionTab(cx, item(), func() bool { overflows.Get(); return width.Get() > 0 }, menuTarget)
						})},
				}},
			},
			core.Show{When: overflows.Get, Then: w.sessionOverflow},
		},
	}
}

func (w *workspace) sessionOverflow(cx *core.Scope) core.Node {
	return ui.Menu{Label: "显示所有会话", TestID: "session-overflow", Align: core.AlignEnd, MaxHeight: 320,
		Trigger: ui.Button{Icon: lucide.ChevronDown, Variant: ui.ButtonGhost, Side: sessionTabHeight, IconSize: 16},
		Children: []core.Node{core.Each(w.sessions.Get, func(s *session) int { return s.id },
			func(_ *core.Scope, item func() *session, _ func() int) core.Node {
				s := item()
				return ui.MenuItem{TestID: fmt.Sprintf("session-menu-%d", s.id), TextFunc: s.tabLabel,
					Checked: func() bool { w.revision.Get(); return w.active == s }, OnSelect: func() { w.selectSession(s) }}
			})},
	}
}

func (s *session) tabTitle() string { return fmt.Sprintf("%s", s.name) }

func (s *session) tabLabel() string {
	label := s.tabTitle()
	if status := s.status.Get(); status != "" {
		return label + " · " + status
	}
	return label
}

func (w *workspace) sessionTab(cx *core.Scope, s *session, laidOut func() bool, menuTarget *core.Signal[*session]) core.Node {
	selected := func() bool { w.revision.Get(); return w.active == s && w.page == "" }
	var frame core.Ref
	cx.Effect(func() {
		if selected() && laidOut() {
			frame.Reveal(core.RevealOptions{Margin: core.Symmetric(0, sessionFocusGap)})
		}
	})
	label := s.tabTitle()
	closeLabel := "关闭会话 " + label
	colors := ui.ColorsOf(cx)
	menuItemPaint := func() core.Style {
		return core.Style{CornerRadius: ui.RadiusControl - 2, Hover: &core.Style{Background: colors.Hover()},
			Active: &core.Style{Background: colors.Pressed()}, FocusVisible: focusRing(paletteFor(cx))}
	}
	face := core.View{Ref: &frame, Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter,
		MaxWidth: core.Pt(sessionTabMaxWidth), Height: core.Pt(sessionTabHeight), FlexShrink: 0},
		StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			if selected() {
				return core.Style{Background: p.selected}
			}
			return core.Style{}
		}),
		Children: []core.Node{
			base.Tab{
				TestID:    fmt.Sprintf("session-tab-%d", s.id),
				LabelFunc: s.tabLabel,
				Selected:  selected,
				Tooltip:   chromeTip(cx, "", s.tabLabel), OnPress: func(core.PressEvent) { w.selectSession(s) },
				Style: core.Style{
					Direction:  core.Row,
					AlignItems: core.AlignCenter,
					Height:     core.Pt(sessionTabHeight),
					FlexGrow:   1,
					FlexShrink: 1,
					MinWidth:   core.Pt(0),
					Padding:    core.Symmetric(0, 8),
					Gap:        2,
				},
				StyleFunc: menuItemPaint,
				Children: []core.Node{
					core.Show{When: func() bool { return s.status.Get() == "" }, Then: func(*core.Scope) core.Node {
						return ui.Icon(lucide.Terminal, 12, colors.Muted)
					}, Else: func(*core.Scope) core.Node { return ui.Icon(lucide.CircleStop, 14, colors.Muted) }},
					core.Text{Content: label, MaxLines: 1, EllipsizeMode: core.EllipsizeTail, Style: ui.TypeBody.Merge(core.Style{FlexShrink: 1, MinWidth: core.Pt(0)}),
						StyleFunc: ui.Colored(colors.Text)},
				},
			},
			core.Show{When: selected, Then: func(*core.Scope) core.Node {
				return base.Button{TestID: fmt.Sprintf("session-close-%d", s.id), Label: closeLabel, Tooltip: chromeTip(cx, closeLabel, nil),
					OnPress: func(core.PressEvent) { w.closeSession(s) },
					Style: core.Style{Width: core.Pt(22), Height: core.Pt(22), Margin: core.Edges{Left: 2, Right: 1},
						FlexShrink: 0, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
					StyleFunc: menuItemPaint,
					Children:  []core.Node{ui.Icon(lucide.X, 13, colors.Text)},
				}
			}},
		},
	}
	return w.tabContextMenu(cx, s, face, menuTarget)
}
