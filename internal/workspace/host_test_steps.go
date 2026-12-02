package workspace

import (
	"strconv"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

type stepState uint8

const (
	stepWaiting stepState = iota
	stepRunning
	stepDone
	stepFailed
)

func (v hostTestProgress) summary() string {
	n := 0
	for _, state := range [...]stepState{v.tcpState, v.sshState} {
		if state == stepDone {
			n++
		}
	}
	return "已完成 " + strconv.Itoa(n) + "/2"
}

func testStep(cx *core.Scope, n int, title, id string, state func() stepState, status func() string) core.Node {
	badge := core.View{AccessibilityElementsHidden: func() bool { return true }, Style: core.Style{Width: core.Pt(22), Height: core.Pt(22), FlexShrink: 0, CornerRadius: 11, BorderWidth: 1, AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
		StyleFunc: paint(cx, func(p palette) core.Style {
			s := core.Style{Background: p.surface, BorderColor: p.border}
			switch state() {
			case stepRunning:
				s.BorderColor = p.accent
			case stepDone:
				s.Background, s.BorderColor = cx.Palette().Success, cx.Palette().Success
			case stepFailed:
				s.BorderColor = cx.Palette().Danger
			}
			return s
		}), Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			switch state() {
			case stepDone:
				return ui.Icon(lucide.Check, 14, func() core.Color { return paletteFor(cx).surface })
			case stepFailed:
				return ui.Icon(lucide.X, 14, func() core.Color { return cx.Palette().Danger })
			default:
				return core.Text{Content: strconv.Itoa(n), Style: core.Style{FontWeight: core.FontWeightSemibold}, StyleFunc: paint(cx, func(p palette) core.Style {
					if state() == stepRunning {
						return core.Style{Color: p.accent}
					}
					return core.Style{Color: p.controlText}
				})}
			}
		})}}
	return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignStart, Padding: core.Symmetric(14, 0), Gap: 12},
		StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Borders: core.Edges{Top: 1}, BorderColor: p.border} }),
		Children: []core.Node{badge, core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Gap: 5}, Children: []core.Node{
			core.Text{Content: title, Style: core.Style{FontWeight: core.FontWeightSemibold}},
			core.Text{TestID: id, Role: core.RoleStatus, LiveRegion: core.LiveRegionPolite, ContentFunc: status, StyleFunc: paint(cx, func(p palette) core.Style { return core.Style{Color: p.controlText} })},
		}}}}
}
