package workspace

import (
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"cyros.com/shell/internal/config"
	_ "github.com/nsgo-dev/nsgo" // Link the native test host for nsgo test -target macos.
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

func TestConfigureTerminalCursor(t *testing.T) {
	for _, tc := range []struct {
		style                 string
		native                terminal.CursorStyle
		blinkCode, steadyCode byte
	}{
		{"block", terminal.CursorBlock, '1', '2'},
		{"underline", terminal.CursorUnderline, '3', '4'},
		{"bar", terminal.CursorBar, '5', '6'},
		{"", terminal.CursorBlock, '1', '2'},
	} {
		for _, blink := range []bool{false, true} {
			prefs := config.Settings{CursorStyle: tc.style, CursorBlink: blink}
			opts := configureTerminalCursor(terminal.Options{Scrollback: 123}, prefs)
			if opts.Cursor != tc.native || opts.CursorBlink != blink || opts.Scrollback != 123 {
				t.Fatalf("style %q, blink %t: %+v", tc.style, blink, opts)
			}
			code := tc.steadyCode
			if blink {
				code = tc.blinkCode
			}
			if got, want := string(terminalCursorSequence(opts.Cursor, blink)), "\x1b["+string(code)+" q"; got != want {
				t.Fatalf("style %q, blink %t: DECSCUSR = %q, want %q", tc.style, blink, got, want)
			}
		}
	}
}

func TestNativeTerminalTheme(t *testing.T) {
	for _, tc := range []struct {
		p                  config.Palette
		cursor, cursorText string
	}{{lightColors, lightColors.Text, lightColors.Terminal}, {darkColors, darkColors.Gold, darkColors.ActiveInk}} {
		p := tc.p
		got := nativeTerminalTheme(p, tc.cursor, tc.cursorText)
		if got.Background != parseColor(p.Terminal) || got.Foreground != parseColor(p.Text) || got.Cursor != parseColor(tc.cursor) || got.CursorText != parseColor(tc.cursorText) || got.Selection != parseColor(p.TerminalSelection) {
			t.Fatalf("unexpected terminal appearance: %+v", got)
		}
		for i, color := range p.ANSI {
			if got.Palette[i] != parseColor(color) {
				t.Fatalf("wrong ANSI color at %d", i)
			}
		}
	}
}

func TestTerminalColorsFollowSystemWithoutLosingOutput(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses headless canvas recording")
	}
	prefs := config.Defaults()
	prefs.LineNumbers = true
	app, term, _, _ := startTerminalView(t, prefs)
	term.Feed([]byte("session remains open"))
	for _, dark := range []bool{true, false} {
		app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, Dark: dark})
		p := lightColors
		if dark {
			p = darkColors
		}
		want := tint(parseColor(p.Terminal), parseColor(p.Text), 5)
		found := false
		for _, op := range app.Find("id:terminal-line-numbers").Ops {
			if op.Color == want {
				found = true
				break
			}
		}
		if !found || !strings.Contains(term.Text(), "session remains open") {
			t.Fatalf("terminal did not retain output and repaint gutter for dark=%t", dark)
		}
	}
}

func startTerminalView(t *testing.T, prefs config.Settings) (*nsgotest.App, *terminal.Terminal, net.Conn, *core.Scope) {
	t.Helper()
	local, peer := net.Pipe()
	t.Cleanup(func() { peer.Close(); local.Close() })
	term, err := terminal.New(configureTerminalCursor(terminal.Options{Conn: local}, prefs))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })
	s := &session{name: "Test terminal", term: term}
	var scope *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		w := &workspace{settings: prefs}
		return w.terminalNode(s)
	}, nsgotest.Size(420, 300), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	return app, term, peer, scope
}

func startClipboardTerminalView(t *testing.T, prefs config.Settings) (*nsgotest.App, *terminal.Terminal, net.Conn, *core.Scope) {
	t.Helper()
	app, term, peer, scope := startTerminalView(t, prefs)
	var previous []core.ClipboardItem
	var readErr error
	if nsgotest.Target() != "" {
		app.Post(func() {
			scope.ReadClipboardItems(func(items []core.ClipboardItem, err error) { previous, readErr = items, err })
		})
		app.Settle()
		if readErr != nil {
			t.Skipf("cannot preserve the native clipboard: %v", readErr)
		}
		t.Cleanup(func() { app.Post(func() { scope.WriteClipboardItems(previous) }); app.Settle() })
	}
	app.Post(func() { scope.SetClipboard("original") })
	app.Settle()
	return app, term, peer, scope
}

func TestTerminalCopiesAfterSelection(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		name := "disabled"
		if enabled {
			name = "enabled"
		}
		t.Run(name, func(t *testing.T) {
			prefs := config.Defaults()
			prefs.CopyOnSelect, prefs.LineNumbers = enabled, true
			app, term, _, scope := startClipboardTerminalView(t, prefs)
			term.Feed([]byte("hello world"))
			app.Settle()
			const screen = "id:terminal-screen"
			start, end := core.Point{X: 14, Y: 12}, core.Point{X: 78, Y: 12}
			app.Find("id:terminal-line-numbers")
			if nsgotest.Target() == "" {
				app.HoverAt(screen, start)
				app.MouseDownAt(screen, start, core.MouseButtonLeft)
				// The simulated host exposes raw mouse events separately from a
				// press; drive the terminal's selection and observer together.
				id := app.Find(screen).ID
				app.Report(nsgotest.Event{Kind: nsgotest.EventPressDown, ID: id, Point: start, Count: 1})
				app.HoverAt(screen, end)
				if app.Clipboard != "original" {
					t.Fatalf("copy-on-select=%t: clipboard changed before release: %q", enabled, app.Clipboard)
				}
				app.MouseUpAt(screen, end, core.MouseButtonLeft)
				app.Report(nsgotest.Event{Kind: nsgotest.EventPressUp, ID: id, Point: end, Count: 1})
			} else {
				app.DragAt(screen, start, core.Point{X: end.X - start.X})
				if enabled {
					app.Screenshot("terminal-selection")
				}
			}
			var copied string
			app.Post(func() { scope.ReadClipboard(func(text string) { copied = text }) })
			app.Settle()
			if enabled && !strings.Contains(copied, "hello") {
				t.Fatalf("selection clipboard = %q", copied)
			}
			if !enabled && copied != "original" {
				t.Fatalf("disabled selection changed clipboard: %q", copied)
			}
		})
	}
}

func TestTerminalRightClickPasteIsBracketed(t *testing.T) {
	prefs := config.Defaults()
	prefs.RightClickPaste = true
	app, term, peer, _ := startClipboardTerminalView(t, prefs)
	term.Feed([]byte("\x1b[?2004h"))
	app.Settle()
	app.RightClick("id:terminal-screen")
	if len(app.Query("role:menuitem")) != 0 {
		t.Fatal("right-click paste unexpectedly opened the menu")
	}
	want := "\x1b[200~original\x1b[201~"
	if err := peer.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(want))
	if _, err := io.ReadFull(peer, got); err != nil || string(got) != want {
		t.Fatalf("right-click wrote %q, %v; want %q", got, err, want)
	}
}

func TestTerminalRightClickFallsBackToContextMenu(t *testing.T) {
	prefs := config.Defaults()
	prefs.RightClickPaste, prefs.LineNumbers = false, false
	app, _, _, _ := startTerminalView(t, prefs)
	if len(app.Query("id:terminal-line-numbers")) != 0 {
		t.Fatal("disabled line numbers still reserved a gutter")
	}
	app.RightClick("id:terminal-screen")
	app.Find("id:terminal-menu-paste")
}
