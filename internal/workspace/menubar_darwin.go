package workspace

import (
	"fmt"

	"cyros.com/shell/assets"
	"github.com/egoist/mygo"
)

// applyMenuBarIcon makes the menu bar icon follow settings.ShowMenuBarIcon:
// on, the status item is created if missing; off, it is removed. With
// nothing to change it does nothing, so settings may call it after every
// save. It reports a failure to register the icon; without a window, as in
// tests, there is nothing to restore and it does nothing. Main thread.
func (w *workspace) applyMenuBarIcon() error {
	if w.closed || w.win == nil {
		return nil
	}
	if !w.settings.ShowMenuBarIcon {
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
