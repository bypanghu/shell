package workspace

import (
	"cyros.com/shell/assets"
	"github.com/egoist/mygo/ui"
)

var headerIcon, _ = ui.DecodeBitmap(assets.HeaderIcon)
var plusIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M12 5v14M5 12h14"/></svg>`))
var settingsIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linejoin="round"><path d="m9.5 4 .7-2h3.6l.7 2 1.5.9 2.1-.4 1.8 3.1-1.4 1.6v1.7l1.4 1.6-1.8 3.1-2.1-.4-1.5.9-.7 2h-3.6l-.7-2-1.5-.9-2.1.4-1.8-3.1 1.4-1.6V9.2L4.1 7.6l1.8-3.1 2.1.4z" transform="translate(0 2)"/><circle cx="12" cy="12" r="3"/></svg>`))

// Keep the system traffic lights, including their native full-screen and zoom
// menus. The blank area alone is draggable, not the controls around it.
func (w *workspace) header(c *ui.Context) {
	bar := c.TitleBar()
	ui.Row(c).Height(max(bar.Height, 52)).Padding(0, bar.Right+14, 0, bar.Left+14).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Image(c, headerIcon).Size(24, 24)
		w.headerNavigation(c)
		ui.Row(c).Grow(1).Height(52).DragWindow()
		if s := w.active; w.page == "" && s != nil && s.openFiles != nil && !s.exited() {
			ui.Button(c.Key("host-files"), "文件管理").Label("文件管理 · " + s.name).OnClick(func() { w.openHostFiles(s) })
		}
		w.screenshotMenu(c)
		headerAction(c, plusIcon, "新建本地会话", "新建本地会话", false, w.openLocal)
		headerAction(c, settingsIcon, "设置", "设置 (⌘,)", w.page == "settings", func() { w.show("settings") })
	})
}

func headerAction(c *ui.Context, icon *ui.SVG, label, tip string, active bool, action func()) {
	b := ui.ButtonBase(c.Key(label)).Label(label).Tooltip(tip).Size(32, 32).Radius(appCornerRadius).Center()
	applyControlFeedback(b, c.Theme(), active)
	b.Children(func() { ui.Icon(c, icon).Size(16, 16).TextColor(c.Theme().Text) }).OnClick(action)
}
