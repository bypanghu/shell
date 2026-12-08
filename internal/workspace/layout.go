package workspace

import "github.com/egoist/mygo/ui"

func (w *workspace) layout(c *ui.Context) {
	w.themeFrame(c)
	if w.profilesUI.attempt == nil && w.shots.recording == "" && c.Shortcut(ui.Cmd, ui.KeyComma) {
		w.show("settings")
	}
	ui.Column(c).Fill().AlignItems(ui.Stretch).Children(func() {
		w.header(c)
		ui.Column(c.Key(w.page)).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Children(func() {
			switch w.page {
			case hostFilesPage:
				w.hostFilesView(c)
			case "profiles":
				w.profilesPage(c)
			case "settings":
				w.settingsPage(c)
			default:
				w.terminalWorkspace(c)
			}
		})
	})
	if w.page == "profiles" {
		w.hostOverlay(c)
	}
	if a := w.profilesUI.attempt; a != nil {
		w.hostProgressView(c, a)
	}
	for _, msg := range w.messages {
		c.Toast(msg)
	}
	w.messages = nil
}
