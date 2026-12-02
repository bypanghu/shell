package workspace

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
)

// Bind the native scroll layer and caret input exposed by NSGo's rendered
// terminal. Keep its editor, selection, and composition handlers intact.
func terminalScreen(view terminal.View, offset *core.Signal[core.Points]) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		return bindTerminalParts(view.Render(cx), func(scroll core.Scroll) {
			if offset != nil && scroll.Ref != nil && scroll.TestID == view.TestID+"-scroll" {
				cx.WatchScroll(func() *core.Ref { return scroll.Ref }, func(e core.ScrollEvent) { offset.Set(e.Offset.Y) })
			}
		}, func(input core.Input) core.Input {
			if cx.Env().OS() == core.OSMacOS && input.HideCaret && input.OnCompositionChange != nil {
				return terminalIMEInput(input, refreshTerminalIME)
			}
			return input
		})
	})
}

func bindTerminalParts(node core.Node, scroll func(core.Scroll), input func(core.Input) core.Input) core.Node {
	switch n := node.(type) {
	case core.Scroll:
		scroll(n)
	case core.Input:
		return input(n)
	case base.ContextMenu:
		n.Trigger = bindTerminalParts(n.Trigger, scroll, input)
		return n
	case core.View:
		for i, child := range n.Children {
			n.Children[i] = bindTerminalParts(child, scroll, input)
		}
		return n
	}
	return node
}

func terminalIMEInput(input core.Input, refresh func()) core.Input {
	onLayout, onFocus := input.OnLayout, input.OnFocus
	input.OnLayout = func(b core.Bounds) {
		if onLayout != nil {
			onLayout(b)
		}
		if input.Ref.HoldsFocus() {
			refresh()
		}
	}
	input.OnFocus = func() {
		if onFocus != nil {
			onFocus()
		}
		refresh()
	}
	return input
}
