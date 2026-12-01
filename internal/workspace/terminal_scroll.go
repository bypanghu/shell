package workspace

import (
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
)

// NSGo 0.4 exposes the scroll layer's ref on the rendered Scroll node,
// not on terminal.Ref. Observe that same layer (including programmatic
// scrolling after output); don't create a second scroll view or poll the PTY.
func terminalWithScrollOffset(view terminal.View, offset *core.Signal[core.Points]) core.Node {
	return core.Func(func(cx *core.Scope) core.Node {
		root := view.Render(cx)
		if ref := terminalScrollRef(root, view.TestID+"-scroll"); ref != nil {
			cx.WatchScroll(func() *core.Ref { return ref }, func(e core.ScrollEvent) { offset.Set(e.Offset.Y) })
		}
		return root
	})
}

func terminalScrollRef(node core.Node, id string) *core.Ref {
	switch n := node.(type) {
	case core.Scroll:
		if n.TestID == id {
			return n.Ref
		}
	case base.ContextMenu:
		return terminalScrollRef(n.Trigger, id)
	case core.View:
		for _, child := range n.Children {
			if ref := terminalScrollRef(child, id); ref != nil {
				return ref
			}
		}
	}
	return nil
}
