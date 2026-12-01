package workspace

import (
	"strconv"
	"strings"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
)

func (w *workspace) terminalNode(s *session) core.Node {
	prefs := w.settings
	return core.Func(func(cx *core.Scope) core.Node {
		ref := &terminal.Ref{}
		view := terminal.View{
			Terminal:  s.term,
			Ref:       ref,
			Font:      core.Font{Family: prefs.Font, Size: core.Points(prefs.Size)},
			Theme:     nativeTerminalTheme(prefs.LightTheme, terminal.LightTheme()),
			DarkTheme: nativeTerminalTheme(prefs.DarkTheme, terminal.DarkTheme()),
			AutoFocus: true, MinimumContrast: 4.5,
			RightClickAction: terminal.RightClickContextMenu,
			Padding:          terminal.Padding{X: 12, Y: terminalPaddingY},
			Style:            fill, Label: s.name, TestID: "terminal",
		}
		// Preserve NSGo's platform bindings, including Ctrl+C (interrupt) on
		// non-Apple keyboards, and normal Command+C/Command+V on macOS.
		if prefs.RightClickPaste {
			view.RightClickAction = terminal.RightClickPaste
		}
		var gutter core.Node
		var screen core.Node = view
		if prefs.LineNumbers {
			rows := core.NewSignal(cx, 0)
			view.OnSizeChange = func(_, n int) { rows.Set(n) }
			offset := core.NewSignal(cx, core.Points(0))
			screen = terminalWithScrollOffset(view, offset)
			gutter = terminalGutter(cx, view, rows.Get, offset.Get)
		}

		// Observe the native selection rather than implementing a competing
		// gesture or copying on every mouse move during a drag.
		if prefs.CopyOnSelect {
			bindTerminalSelectionCopy(cx, ref)
		}
		return core.View{
			Style:     core.Style{Direction: core.Row, FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), MinHeight: core.Pt(0), Overflow: core.Hidden},
			StyleFunc: func() core.Style { return core.Style{CornerRadius: cx.Theme().Radius} },
			Children:  []core.Node{gutter, screen},
		}
	})
}

// NSGo v0.4.0 exposes only a boolean selection state, not selection events.
// Watch for a new selection during a desktop left-button gesture, then copy
// once on release. Tracking the transition avoids rewriting the clipboard
// when a user clicks elsewhere while a prior terminal selection is visible.
func bindTerminalSelectionCopy(cx *core.Scope, ref *terminal.Ref) {
	var wasDown, sawEmpty bool
	cx.Effect(func() {
		down := core.MouseButtonHeld(cx, core.MouseButtonLeft)
		if down {
			// Subscribe to Ref.Selected only while the button is down: the ref
			// may not yet be bound when this effect first runs during mounting.
			selected := ref.Selected()
			if !wasDown {
				sawEmpty = false
			}
			sawEmpty = sawEmpty || !selected
		} else if wasDown && sawEmpty {
			// Read selection text from the emulator after release, without
			// waiting for another paint. Copy ignores an empty selection.
			cx.Post(ref.Copy)
		}
		wasDown = down
	})
}

func nativeTerminalTheme(source config.TerminalTheme, fallback *terminal.Theme) *terminal.Theme {
	theme := *fallback
	theme.Background = terminalColor(source.Background, theme.Background)
	theme.Foreground = terminalColor(source.Foreground, theme.Foreground)
	theme.Cursor = terminalColor(source.Cursor, theme.Cursor)
	theme.Selection = terminalColor(source.Selection, theme.Selection)
	for i, value := range source.Palette {
		theme.Palette[i] = terminalColor(value, theme.Palette[i])
	}
	return &theme
}

func terminalColor(value string, fallback core.Color) core.Color {
	if len(value) == 7 && strings.HasPrefix(value, "#") {
		if n, err := strconv.ParseUint(value[1:], 16, 24); err == nil {
			return core.RGB(uint32(n))
		}
	}
	return fallback
}

func configureTerminalCursor(opts terminal.Options, prefs config.Settings) terminal.Options {
	opts.Cursor, opts.CursorBlink = terminalCursorStyle(prefs.CursorStyle), prefs.CursorBlink
	return opts
}

func terminalCursorStyle(style string) terminal.CursorStyle {
	switch style {
	case "bar":
		return terminal.CursorBar
	case "underline":
		return terminal.CursorUnderline
	default:
		return terminal.CursorBlock
	}
}

func (w *workspace) applyCursorPreferences() {
	style := terminalCursorStyle(w.settings.CursorStyle)
	sequence := terminalCursorSequence(style, w.settings.CursorBlink)
	for _, s := range w.sessions.GetUntracked() {
		if s.term != nil {
			s.term.SetCursor(style)
			// Feed interprets DECSCUSR locally, never forwarding it to the PTY.
			// NSGo v0.4.0 has no live setter for the default blink flag, so a
			// later VT reset can restore the blink default from session startup.
			s.term.Feed(sequence)
		}
	}
}

func terminalCursorSequence(style terminal.CursorStyle, blink bool) []byte {
	// DECSCUSR assigns consecutive blinking/steady codes to each shape.
	code := 1
	switch style {
	case terminal.CursorUnderline:
		code = 3
	case terminal.CursorBar:
		code = 5
	}
	if !blink {
		code++
	}
	return []byte{'\x1b', '[', byte('0' + code), ' ', 'q'}
}
