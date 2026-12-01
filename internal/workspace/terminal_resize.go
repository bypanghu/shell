package workspace

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const terminalResizeDelay = 80 * time.Millisecond

// NSGo resizes both the emulator and the PTY when the terminal canvas changes
// size. Clip the last grid during live resize so a prompt redraw for one width
// doesn't arrive after the grid has already reflowed to the next width.
func terminalViewport(cx *core.Scope, children ...core.Node) core.Node {
	size := core.NewSignal(cx, core.Size{})
	var stop func() bool
	return core.View{TestID: "terminal-viewport", Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinHeight: core.Pt(0), MinWidth: core.Pt(0), Position: core.Relative, Overflow: core.Hidden},
		OnLayout: func(b core.Bounds) {
			if stop != nil {
				stop()
				stop = nil
			}
			next, prev := b.Size, size.GetUntracked()
			if next.Width <= 0 || next.Height <= 0 || next == prev {
				return
			}
			if prev == (core.Size{}) {
				size.Set(next)
				return
			}
			stop = cx.AfterFunc(terminalResizeDelay, func() { stop = nil; size.Set(next) })
		},
		Children: []core.Node{core.Show{When: func() bool { return size.Get() != (core.Size{}) }, Then: func(*core.Scope) core.Node {
			return core.View{Style: core.Style{Position: core.Absolute, Left: core.Pt(0), Top: core.Pt(0), Direction: core.Row}, StyleFunc: func() core.Style {
				s := size.Get()
				return core.Style{Width: core.Pt(s.Width), Height: core.Pt(s.Height)}
			}, Children: children}
		}}},
	}
}
