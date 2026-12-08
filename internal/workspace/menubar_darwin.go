package workspace

import (
	"fmt"

	"cyros.com/shell/assets"
	"github.com/egoist/mygo"
)

// Keep a temporary icon until the first reveal after login, then follow
// the saved preference. Called on the main thread.
func (w *workspace) applyMenuBarIcon() error {
	if w.closed || w.win == nil {
		return nil
	}
	if !w.loginPending && !w.settings.ShowMenuBarIcon {
		w.closeMenuBarIcon()
		return nil
	}
	if w.menuBar != nil {
		return nil
	}
	// No menu on the item: a menu would take the click, which restores the
	// window instead.
	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "dev.cyros.shell.menubar", // macOS keeps where the user dragged it with ⌘
		Icon:           assets.MenuBarIcon,
		IconIsTemplate: true,
		ToolTip:        "Cyros Shell",
	})
	if err != nil {
		return fmt.Errorf("无法显示菜单栏图标：%w", err)
	}
	tray.OnClick(w.restoreWindow)
	w.menuBar = tray
	return nil
}

// closeMenuBarIcon removes the menu bar icon, if it is shown.
func (w *workspace) closeMenuBarIcon() {
	if w.menuBar != nil {
		w.menuBar.Destroy()
		w.menuBar = nil
	}
}
