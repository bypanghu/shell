package workspace

import (
	"slices"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type tabCloseMode int

const (
	closeTarget tabCloseMode = iota
	closeOthers
	closeLeft
	closeRight
)

func (mode tabCloseMode) matches(index, target int) bool {
	switch mode {
	case closeOthers:
		return index != target
	case closeLeft:
		return index < target
	case closeRight:
		return index > target
	default:
		return index == target
	}
}

func (w *workspace) closeSession(s *session) { w.closeTabs(s, closeTarget) }

func (w *workspace) closeTabs(target *session, mode tabCloseMode) {
	all := w.sessions.GetUntracked()
	i := slices.Index(all, target)
	if i < 0 {
		return
	}
	var kept, closed []*session
	for j, s := range all {
		if mode.matches(j, i) {
			closed = append(closed, s)
		} else {
			kept = append(kept, s)
		}
	}
	if len(closed) == 0 {
		return
	}
	w.cx.Batch(func() {
		w.sessions.Set(kept)
		if slices.Contains(closed, w.active) {
			w.active = target
			if mode == closeTarget {
				w.active = nil
				if len(kept) > 0 {
					w.active = kept[min(i, len(kept)-1)]
				}
			}
			if w.page == "" {
				w.show("")
			}
		}
	})
	w.cx.Post(func() {
		for _, s := range closed {
			s.term.Close()
		}
	})
}

func (w *workspace) tabContextMenu(cx *core.Scope, target *session, face core.Node, menuTarget *core.Signal[*session]) core.Node {
	return ui.ContextMenu{Trigger: face, Style: core.Style{FlexShrink: 0},
		Open: func() bool { return menuTarget.Get() == target },
		OnOpenChange: func(open bool, _ base.Reason) {
			if open {
				menuTarget.Set(target)
			} else if menuTarget.GetUntracked() == target {
				menuTarget.Set(nil)
			}
		}, Children: []core.Node{
			ui.MenuItem{Text: "复制一个", OnSelect: func() { w.duplicateSession(target) }},
			ui.MenuItem{Text: "复制 IP", Disabled: func() bool { return target.address() == "" }, OnSelect: func() {
				if host := target.address(); host != "" {
					cx.SetClipboard(host)
				}
			}},
			ui.MenuSeparator{},
			ui.MenuItem{Text: "关闭", OnSelect: func() { w.closeSession(target) }},
			ui.MenuItem{Text: "关闭其他", Disabled: func() bool { return len(w.sessions.Get()) < 2 }, OnSelect: func() { w.closeTabs(target, closeOthers) }},
			ui.MenuItem{Text: "关闭左侧", Disabled: func() bool { return slices.Index(w.sessions.Get(), target) <= 0 }, OnSelect: func() { w.closeTabs(target, closeLeft) }},
			ui.MenuItem{Text: "关闭右侧", Disabled: func() bool { all := w.sessions.Get(); return slices.Index(all, target) == len(all)-1 }, OnSelect: func() { w.closeTabs(target, closeRight) }},
		}}
}
