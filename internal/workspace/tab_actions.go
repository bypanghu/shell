package workspace

import (
	"slices"

	"github.com/egoist/mygo/ui"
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
	all := w.sessions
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
	w.sessions = kept
	if slices.Contains(closed, w.active) {
		w.active = target
		if mode == closeTarget {
			w.active = nil
			if len(kept) > 0 {
				w.active = kept[min(i, len(kept)-1)]
			}
		}
	}
	w.syncHostMonitor()
	for _, s := range closed {
		s.close()
	}
	w.refresh()
}

func (w *workspace) tabContextMenu(m *ui.Menu, target *session, services ui.Services) {
	i := slices.Index(w.sessions, target)
	if m.Item("复制一个").Disabled(i < 0).Chosen() {
		w.duplicateSession(target)
	}
	if host := target.address(); m.Item("复制 IP").Disabled(i < 0 || host == "").Chosen() {
		services.WriteClipboard(host)
	}
	if target.openFiles != nil && m.Item("文件管理").Disabled(i < 0 || target.exited()).Chosen() {
		w.openHostFiles(target)
	}
	m.Separator()
	if m.Item("关闭").Disabled(i < 0).Chosen() {
		w.closeSession(target)
	}
	if m.Item("关闭其他").Disabled(i < 0 || len(w.sessions) < 2).Chosen() {
		w.closeTabs(target, closeOthers)
	}
	if m.Item("关闭左侧").Disabled(i <= 0).Chosen() {
		w.closeTabs(target, closeLeft)
	}
	if m.Item("关闭右侧").Disabled(i < 0 || i == len(w.sessions)-1).Chosen() {
		w.closeTabs(target, closeRight)
	}
}
