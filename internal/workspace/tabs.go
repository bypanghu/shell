package workspace

import (
	"math"
	"time"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo/ui"
)

const (
	sessionTabMaxWidth = 160
	sessionTabHeight   = 26
	sessionTabGap      = 8
	sessionStripSize   = 40
	sessionAddWidth    = 28
	sessionStripGap    = 4
	sessionStripPad    = 5
)

func workspaceTabRow(c *ui.Context, palette config.Palette) ui.Element {
	return ui.Row(c).Height(sessionStripSize).Shrink(0).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(ui.Hex(palette.Border))
}

func (w *workspace) sessionStrip(c *ui.Context) {
	w.syncSessionOutputs()
	palette := terminalPalette(w.settings.Accent, c.Theme().Dark)
	var dotAlpha float32
	for _, s := range w.sessions {
		if s.hasOutput && !(w.active == s && w.page == "") {
			dotAlpha = activityDotAlpha(c)
			break
		}
	}
	strip := workspaceTabRow(c, palette).Padding(0, sessionStripPad).Gap(sessionStripGap).Background(ui.Hex(palette.Shell))
	strip.Children(func() {
		w.sessionAddMenu(c, palette)
		width := strip.Bounds().W
		if width <= 0 {
			width, _ = c.Size()
		}
		var required float32 = 8 // room for the first and last focus rings
		for i, s := range w.sessions {
			if i > 0 {
				required += sessionTabGap
			}
			selected := w.active == s && w.page == ""
			required += sessionTabWidth(s.name, selected, !selected && s.hasOutput)
		}
		ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Height(34).Children(func() {
			ui.Row(c).Role(ui.RoleTabList).Label("打开的会话").FocusGroup(ui.Horizontal).
				Height(34).Padding(0, 4).Gap(sessionTabGap).AlignItems(ui.Center).Children(func() {
				for _, s := range w.sessions {
					w.sessionTab(c, s, palette, dotAlpha)
				}
			})
		})
		if required > width-2*sessionStripPad-sessionAddWidth-sessionStripGap {
			ui.MenuButton(c, "⌄", func(m *ui.Menu) {
				for _, s := range w.sessions {
					if m.Item(s.tabLabel()).Checked(w.active == s && w.page == "").Chosen() {
						w.selectSession(s)
					}
				}
			}).Size(28, sessionTabHeight).Shrink(0).Label("显示所有会话").Tooltip("显示所有会话")
		}
	})
}

func (w *workspace) sessionAddMenu(c *ui.Context, palette config.Palette) {
	b := ui.ButtonBase(c).Key("session-add").Label("新建会话").Tooltip("新建会话").Size(sessionAddWidth, sessionTabHeight).Shrink(0).Center().Radius(6).Background(ui.Hex(palette.Panel))
	tabFeedback(b, palette)
	b.Children(func() { ui.Icon(c, plusIcon).Size(16, 16).TextColor(ui.Hex(palette.Text)) })
	b.Menu(func(m *ui.Menu) {
		if m.Item("Local Terminal").Chosen() {
			w.openLocal()
		}
		if len(w.settings.Profiles) > 0 {
			m.Separator()
		}
		busy := w.profilesUI.attempt != nil || w.profilesUI.fileBusy || w.profilesUI.editor != nil
		for i, p := range w.settings.Profiles {
			if m.Item(p.Label + " · " + profileAddress(p)).Disabled(busy).Chosen() {
				w.startSavedProfile(i, p, false)
			}
		}
	})
}

func sessionTabWidth(name string, selected, hasDot bool) float32 {
	width := float32(34) // icon and horizontal padding
	for _, g := range ui.Shape(name, ui.Font{Size: 13}) {
		width += g.Advance
	}
	if selected {
		width += 26 // close control, trailing margin and the selected frame's two border edges
	} else if hasDot {
		width += 12 // activity indicator dot and gap
	}
	return min(sessionTabMaxWidth, width)
}

func activityDotAlpha(c *ui.Context) float32 {
	if c.Preferences().ReduceMotion {
		return 1
	}
	c.AnimationFrame()
	const period = 1200 * time.Millisecond
	phase := float64(c.Now().UnixNano()%int64(period)) / float64(period)
	return float32(0.25 + 0.75*(0.5+0.5*math.Sin(2*math.Pi*phase)))
}

func activityDotColor(dark bool) ui.Color {
	if dark {
		return ui.Hex("#60A5FA")
	}
	return ui.Hex("#3B82F6")
}

func (w *workspace) sessionTab(c *ui.Context, s *session, palette config.Palette, dotAlpha float32) {
	selected := w.active == s && w.page == ""
	hasDot := !selected && s.hasOutput
	label := s.tabLabel()
	frame := ui.Row(c).Key(s.id).Height(sessionTabHeight).Width(sessionTabWidth(s.name, selected, hasDot)).Shrink(0).
		AlignItems(ui.Center).Radius(6)
	if selected {
		frame.Background(ui.Hex(palette.SegThumb)).Border(1, ui.Hex(palette.Border))
	}
	services := c.Services()
	frame.ContextMenu(func(m *ui.Menu) { w.tabContextMenu(m, s, services) }).Children(func() {
		// Checked exposes the tab state without Selected's automatic accent fill.
		tab := ui.ButtonBase(c).Role(ui.RoleTab).Checked(selected).Label(label).Tooltip(label).
			Row().Grow(1).MinWidth(0).Height(sessionTabHeight).AlignItems(ui.Center).Padding(0, 8).Gap(4).Radius(6)
		if !selected {
			tabFeedback(tab, palette)
		}
		if selected && !s.tabWasSelected {
			tab.ScrollIntoView()
		}
		s.tabWasSelected = selected
		if tab.Clicked() {
			w.selectSession(s)
		}
		tab.Children(func() {
			glyph := "›_"
			if s.exited() {
				glyph = "□"
			}
			ui.Text(c, glyph).Width(14).Shrink(0).FontSize(12).TextColor(ui.Hex(palette.Muted))
			ui.Text(c, s.name).FontSize(13).TextColor(ui.Hex(palette.Text)).Shrink(1).MinWidth(0).SingleLine().Ellipsis("…")
			if hasDot {
				ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(activityDotColor(c.Theme().Dark).Alpha(dotAlpha))
			}
		})
		if selected {
			closeLabel := "关闭会话 " + s.name
			close := ui.ButtonBase(c).Label(closeLabel).Tooltip(closeLabel).Size(22, 22).Margin(0, 2, 0, 0).Shrink(0).
				AlignItems(ui.Center).Justify(ui.Center).Radius(5)
			tabFeedback(close, palette)
			close.Children(func() { ui.Text(c, "×").FontSize(15).TextColor(ui.Hex(palette.Text)) })
			if close.Clicked() {
				w.closeSession(s)
			}
		}
	})
}

func tabFeedback(el ui.Element, palette config.Palette) {
	if el.Pressed() {
		el.Background(ui.Hex(palette.Selected))
	} else if el.Hovered() {
		el.Background(ui.Hex(palette.ControlHover))
	}
}
