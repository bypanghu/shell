package workspace

import (
	"runtime"

	"github.com/egoist/mygo"
)

func (w *workspace) bindWindowLifecycle() {
	w.win.OnClosed(w.close)
	// Pause sampling when the terminal window is no longer in the foreground.
	w.win.OnFocus(func() { w.setMonitorPaused(false) })
	checkFocus := func() { w.setMonitorPaused(!w.win.IsFocused()) }
	w.win.OnShow(checkFocus)
	w.win.OnRestore(checkFocus)
	pause := func() { w.setMonitorPaused(true) }
	w.win.OnBlur(pause)
	w.win.OnHide(pause)
	w.win.OnMinimize(pause)
	w.setMonitorPaused(!w.win.IsFocused())
	if runtime.GOOS != "darwin" {
		return
	}
	// Both the red button and an application quit send OnClose. Only a
	// window close should hide the workspace and keep its shortcuts alive.
	quitting := false
	offQuit := mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting = true })
	offCancel := mygo.App.OnQuitCanceled(func() { quitting = false })
	w.win.OnClose(func(e *mygo.CloseEvent) {
		if !quitting {
			e.PreventDefault()
			w.stopScreenshotShortcutRecording()
			w.win.Hide()
		}
	})
	offActivate := mygo.App.OnActivate(func(hasVisibleWindows bool) {
		if !quitting && !hasVisibleWindows {
			w.restoreWindow()
		}
	})
	w.win.OnClosed(func() {
		offActivate()
		offCancel()
		offQuit()
	})
}

// Both the Dock and the menu bar icon restore the existing workspace.
func (w *workspace) restoreWindow() {
	if w.closed || w.win == nil {
		return
	}
	if w.loginPending {
		w.loginPending = false
		mygo.App.Dock.Show()
		if !w.settings.ShowMenuBarIcon {
			w.closeMenuBarIcon()
		}
		w.openLocal()
	}
	if mygo.App.IsHidden() {
		mygo.App.Show()
	}
	if w.win.IsMinimized() {
		w.win.Restore()
	}
	w.win.Show()
}
