package workspace

import (
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	monitorRailWidth    = 60
	monitorDefaultWidth = 340
	monitorMinWidth     = 300
	monitorDivider      = 1 // ui.Split's default divider, in points.
)

type monitorPanel struct {
	owner            *session
	section          int
	before, expanded mygo.Rectangle
}

// Fit the panel before borrowing space from the terminal. Only shift left
// when the right edge would otherwise leave the current display.
func monitorWindowBounds(parent, area mygo.Rectangle, width int) mygo.Rectangle {
	if area.Width <= parent.Width {
		return parent
	}
	parent.Width = min(area.Width, parent.Width+width-monitorRailWidth)
	parent.X = max(area.X, min(parent.X, area.X+area.Width-parent.Width))
	return parent
}

func (w *workspace) openMonitorPanel(s *session) {
	if w.monitor.details != nil || w.closed || w.active != s || w.page != "" || s.exited() || s.monitor.unsupported {
		return
	}
	d := &monitorPanel{owner: s}
	w.monitor.details = d
	if w.monitor.width == 0 {
		w.monitor.width = monitorDefaultWidth
	}
	if w.win == nil || w.win.IsFullScreen() || w.win.IsMaximized() {
		return
	}
	d.before = w.win.Bounds()
	area := mygo.Screen.DisplayMatching(d.before).WorkArea
	width := int(math.Round(float64(w.monitor.width)))
	d.expanded = monitorWindowBounds(d.before, area, width)
	if d.expanded.Width > d.before.Width {
		// Match the extra space exactly, down to the minimum usable panel.
		w.monitor.width = float32(max(monitorMinWidth, d.expanded.Width-d.before.Width+monitorRailWidth))
	}
	if d.expanded != d.before {
		w.win.SetBounds(d.expanded)
	}
}

func (w *workspace) closeMonitorPanel() {
	d := w.monitor.details
	w.monitor.details = nil
	if d == nil || w.closed || w.win == nil || d.before == d.expanded || w.win.IsFullScreen() {
		return
	}
	// Keep manual window resizes and moves. A divider drag alone doesn't
	// change the outer window, so closing still undoes the original expansion.
	current := w.win.Bounds()
	if restored := d.restoreBounds(current); restored != current {
		w.win.SetBounds(restored)
	}
}

func (d *monitorPanel) restoreBounds(b mygo.Rectangle) mygo.Rectangle {
	if b.Width == d.expanded.Width {
		b.Width = d.before.Width
		if b.X == d.expanded.X {
			b.X = d.before.X
		}
	}
	return b
}

func (w *workspace) terminalWorkspace(c *ui.Context) {
	left := func() {
		ui.Column(c.Key("shell")).Fill().AlignItems(ui.Stretch).Children(func() {
			w.sessionStrip(c)
			w.terminalPage(c)
		})
	}
	s := w.active
	if s == nil || s.address() == "" || s.source.verify || s.exited() || s.monitor.unsupported || s.monitor.run == nil {
		left()
		return
	}
	d := w.monitor.details
	if d == nil || d.owner != s {
		ui.Row(c.Key("monitor-compact")).Fill().AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Grow(1).Basis(0).MinWidth(0).Children(left)
			ui.Box(c).Width(monitorDivider).Shrink(0).Background(c.Theme().Border)
			monitorRail(c.Key("rail"), &s.monitor, func() { w.openMonitorPanel(s) })
		})
		return
	}
	ui.Split(c.Key("monitor-split"), &w.monitor.width, left, func() {
		hostMonitorDetails(c.Key("inspector"), d, w.closeMonitorPanel)
	}).SplitSecond().SplitLimits(ui.SplitLimits{FirstMin: 400, SecondMin: monitorMinWidth, SecondMax: 600}).SplitReset(monitorDefaultWidth).Fill()
}

func (w *workspace) updateMonitorFocus() {
	if w.closed || w.win == nil {
		return
	}
	w.setMonitorPaused(!w.win.IsFocused() || !w.win.IsVisible() || w.win.IsMinimized())
}

func (w *workspace) bindMonitorFocus(win *mygo.Window) {
	win.OnFocus(w.updateMonitorFocus)
	win.OnShow(w.updateMonitorFocus)
	win.OnRestore(w.updateMonitorFocus)
	win.OnBlur(w.updateMonitorFocus)
	win.OnHide(w.updateMonitorFocus)
	win.OnMinimize(w.updateMonitorFocus)
}
