package workspace

import (
	"strings"

	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/terminalread"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

func (w *workspace) terminalPage(c *ui.Context) {
	s := w.active
	if s == nil || s.term == nil {
		ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(12).Children(func() {
			ui.Text(c, "没有打开的会话").TextColor(c.Theme().TextMuted)
			if ui.Button(c, "打开 Local Shell").Clicked() {
				w.openLocal()
			}
		})
		return
	}
	if s.showSSHProgress {
		// OpenSSH writes its own trace to the PTY. Keep the grid interactive for
		// host-key and passphrase prompts; process startup alone is not a login.
		if s.exited() || sshEnteredSession(s.term.Text()) {
			s.showSSHProgress = false
		} else {
			ui.Row(c).Padding(6, 12).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Label("SSH 连接进行中")
				ui.Text(c, "正在连接 SSH · 调试详情和交互提示见下方终端")
				ui.Spacer(c)
				ui.Button(c, "隐藏提示").OnClick(func() { s.showSSHProgress = false })
			})
		}
	}
	p := terminalPalette(w.settings.Accent, c.Theme().Dark)
	viewport := ui.Row(c).Key(s.id).FillWidth().Grow(1).MinWidth(0).MinHeight(0).Clip().Background(ui.Hex(p.Terminal))
	fixed := s.viewport.fixed(c)
	viewport.Children(func() {
		if w.settings.LineNumbers {
			ui.Box(c).Width(terminalGutterWidth).Shrink(0)
		}
		// The plugin owns key/text/composition handling, selection, clipboard
		// gestures, scrollback, theme switching, and grid-to-PTY sizing. Key
		// the parent by session so focus and IME belong to the displayed VT.
		grid := terminal.View(c, s.term).Label(s.name).AutoFocus()
		if !s.redrawHooked {
			s.redrawHooked = terminalread.WatchRedraw(s.term, func() {
				s.outputDirty.Store(true)
			})
		}
		if fixed == (viewportSize{}) {
			grid.FillHeight().Grow(1).MinWidth(0).MinHeight(0)
		} else {
			gutter := float32(0)
			if w.settings.LineNumbers {
				gutter = terminalGutterWidth
			}
			grid.Size(max(fixed.w-gutter, 1), fixed.h).Shrink(0).AlignSelf(ui.Start)
		}
	})
	now, services, gutter := c.Now(), c.Services(), w.settings.LineNumbers
	viewport.DrawOver(func(draw *ui.Painter, r ui.Rect) {
		s.viewport.observe(viewportSize{r.W, r.H}, now, services.Invalidate)
		if gutter {
			drawTerminalGutter(draw, r, s.term, p)
		}
	})
}

// This only dismisses the visual indicator; host trust and authentication are
// exclusively OpenSSH's decisions. A multiplexed connection skips key exchange.
func sshEnteredSession(text string) bool {
	return strings.Contains(text, "debug1: Entering interactive session.") || strings.Contains(text, "mux_client_request_session: master session id:")
}

type terminalPrefs struct {
	font                string
	size                int
	accent              string
	cursor              terminal.CursorStyle
	blink, copyOnSelect bool
	rightClick          terminal.RightClickAction
}

func terminalPreferencesOf(p config.Settings) terminalPrefs {
	return terminalPrefs{font: p.Font, size: p.Size, accent: p.Accent,
		cursor: terminalCursorStyle(p.CursorStyle), blink: p.CursorBlink,
		copyOnSelect: p.CopyOnSelect, rightClick: terminalRightClick(p.RightClickPaste)}
}

func (p terminalPrefs) options(opts terminal.Options) terminal.Options {
	opts.Font, opts.Cursor, opts.NoBlink = p.nativeFont(), p.cursor, !p.blink
	opts.Theme, opts.DarkTheme = p.themes()
	opts.CopyOnSelect, opts.RightClick = p.copyMode(), p.rightClick
	opts.Padding, opts.MinimumContrast = terminal.Padding{X: 12, Y: 8}, 4.5
	// An application in the terminal (including an SSH server) is not the
	// user: only a selection or explicit copy action should set the clipboard.
	opts.NoClipboardWrite = true
	return opts
}

func (p terminalPrefs) nativeFont() terminal.Font {
	return terminal.Font{Family: p.font, Size: float32(p.size)}
}

func (p terminalPrefs) copyMode() terminal.CopyOnSelect {
	if p.copyOnSelect {
		return terminal.CopyOnSelectClipboard
	}
	return terminal.CopyOnSelectNone
}

func (p terminalPrefs) themes() (*terminal.Theme, *terminal.Theme) {
	return nativeTerminalTheme(terminalPalette(p.accent, false)), nativeTerminalTheme(terminalPalette(p.accent, true))
}

func terminalPalette(accent string, dark bool) config.Palette {
	if dark {
		return config.CurrentPalette().WithAccent(accent, true)
	}
	return config.LightPalette().WithAccent(accent, false)
}

func nativeTerminalTheme(p config.Palette) *terminal.Theme {
	th := &terminal.Theme{Background: ui.Hex(p.Terminal), Foreground: ui.Hex(p.Text),
		Cursor: ui.Hex(p.Accent), CursorText: ui.Hex(p.AccentInk), Selection: ui.Hex(p.TerminalSelection)}
	for i, value := range p.ANSI {
		th.Palette[i] = ui.Hex(value)
	}
	return th
}

func terminalCursorStyle(style string) terminal.CursorStyle {
	switch style {
	case config.CursorBar:
		return terminal.CursorBar
	case config.CursorUnderline:
		return terminal.CursorUnderline
	default:
		return terminal.CursorBlock
	}
}

func terminalRightClick(paste bool) terminal.RightClickAction {
	if paste {
		return terminal.RightClickPaste
	}
	return terminal.RightClickContextMenu
}

func (w *workspace) applyTerminalPreferences() {
	p := terminalPreferencesOf(w.settings)
	for _, s := range w.sessions {
		if s.term == nil {
			continue
		}
		before := s.prefs
		if before.font != p.font || before.size != p.size {
			s.term.SetFont(p.nativeFont())
		}
		if before.accent != p.accent {
			s.term.SetTheme(p.themes())
		}
		if before.copyOnSelect != p.copyOnSelect {
			s.term.SetCopyOnSelect(p.copyMode())
		}
		if before.rightClick != p.rightClick {
			_ = terminalread.SetRightClick(s.term, p.rightClick)
		}
		if before.cursor != p.cursor || before.blink != p.blink {
			_ = terminalread.SetDefaultCursor(s.term, p.cursor, p.blink)
		}
		s.prefs = p
	}
	w.refresh()
}
