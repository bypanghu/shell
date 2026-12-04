package workspace

import (
	"image/color"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/terminalread"
	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

func defaultTerminalSettings() config.Settings {
	prefs := config.Defaults()
	prefs.CursorBlink = false
	return prefs
}

func testTerminal(t *testing.T, prefs terminalPrefs) (*session, net.Conn) {
	t.Helper()
	local, peer := net.Pipe()
	t.Cleanup(func() { _ = peer.Close(); _ = local.Close() })
	term, err := terminal.New(prefs.options(terminal.Options{Conn: local}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = term.Close() })
	return &session{id: 1, name: "Test terminal", term: term, prefs: prefs}, peer
}

func awaitExit(t *testing.T, s *session) {
	t.Helper()
	select {
	case <-s.term.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("terminal did not report exit")
	}
}

func readTerminalInput(t *testing.T, peer net.Conn, want string) {
	t.Helper()
	if err := peer.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, len(want))
	if _, err := io.ReadFull(peer, data); err != nil || string(data) != want {
		t.Fatalf("terminal input = %q, %v; want %q", data, err, want)
	}
	// Verify there is no stray newline, duplicate commit, or pending preedit.
	_ = peer.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
	var b [1]byte
	_, err := peer.Read(b[:])
	if e, ok := err.(net.Error); !ok || !e.Timeout() {
		t.Fatalf("unexpected additional byte %q, error %v", b, err)
	}
	_ = peer.SetReadDeadline(time.Time{})
}

func TestMyGoTerminalSelectionPasteAndIME(t *testing.T) {
	prefs := defaultTerminalSettings()
	prefs.CopyOnSelect, prefs.LineNumbers = true, true
	s, peer := testTerminal(t, terminalPreferencesOf(prefs))
	w := &workspace{settings: prefs, active: s, sessions: []*session{s}}
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { w.terminalPage(c) }) }, 420, 300)
	s.term.Feed([]byte("hello world\x1b[?2004h"))
	tt.Frame()
	r, ok := tt.Find(s.name)
	if !ok || r.X < terminalGutterWidth || !tt.Focused(s.name) {
		t.Fatalf("terminal with gutter did not mount and focus: %+v, %v", r, ok)
	}
	x, y := r.X+15, r.Y+13
	tt.SetClipboard("original")
	tt.Press(x, y)
	tt.Move(x+41, y)
	if got := tt.Clipboard(); got != "original" {
		t.Fatalf("clipboard changed before selection ended: %q", got)
	}
	tt.Release(x+41, y)
	if got := tt.Clipboard(); !strings.HasPrefix(got, "hello") {
		t.Fatalf("selection did not copy: %q", got)
	}
	tt.SetClipboard("from clipboard")
	tt.RightClickAt(x, y)
	if len(tt.Menu()) != 0 {
		t.Fatalf("right-click paste showed a menu: %v", tt.Menu())
	}
	readTerminalInput(t, peer, "\x1b[200~from clipboard\x1b[201~")
	w.settings.RightClickPaste, w.settings.CopyOnSelect = false, false
	w.applyTerminalPreferences()
	tt.Frame()
	tt.RightClickAt(x, y)
	if len(tt.Menu()) == 0 {
		t.Fatal("disabling right-click paste did not restore the menu")
	}
	tt.CloseMenu()
	tt.SetClipboard("unchanged")
	tt.Press(x, y)
	tt.Move(x+41, y)
	tt.Release(x+41, y)
	if got := tt.Clipboard(); got != "unchanged" {
		t.Fatalf("disabled copy-on-select altered clipboard: %q", got)
	}

	s.term.Feed([]byte("\x1b[1;2H"))
	tt.Frame()
	before, ok := tt.TextCaret()
	if !ok {
		t.Fatal("no text input window for the terminal cursor")
	}
	tt.Compose("ni", 2)
	s.term.Feed([]byte("\x1b[5;10H"))
	tt.Frame()
	after, ok := tt.TextCaret()
	if !ok || after.X <= before.X || after.Y <= before.Y {
		t.Fatalf("IME candidate bounds did not follow the cursor: %+v -> %+v", before, after)
	}
	tt.Type("你")
	readTerminalInput(t, peer, "你")
}

func TestMyGoTerminalThemeResizeAndScrolledCursor(t *testing.T) {
	prefs := defaultTerminalSettings()
	prefs.LineNumbers = true
	s, _ := testTerminal(t, terminalPreferencesOf(prefs))
	w := &workspace{settings: prefs, active: s, sessions: []*session{s}}
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { w.terminalPage(c) }) }, 420, 300)
	start, ok := terminalread.PaintedGrid(s.term)
	if !ok || start.Rows < 2 || start.First != 1 {
		t.Fatalf("initial grid: %+v, %v", start, ok)
	}
	for _, dark := range []bool{true, false} {
		tt.SetDark(dark)
		p := terminalPalette(w.settings.Accent, dark)
		bg, fg := ui.Hex(p.Terminal), ui.Hex(p.Text)
		want := bg.Mix(fg, .05)
		if got := tt.Image().RGBAAt(2, 2); got != (color.RGBA{R: want.R, G: want.G, B: want.B, A: want.A}) {
			t.Fatalf("gutter did not follow theme dark=%t: %v, want %v", dark, got, want)
		}
	}
	for _, size := range [][2]int{{280, 190}, {640, 340}, {300, 210}, {620, 480}} {
		tt.SetSize(size[0], size[1])
		tt.Advance(terminalResizeDelay / 4)
		if during, _ := terminalread.PaintedGrid(s.term); during.Rows != start.Rows {
			t.Fatalf("live resize changed grid early: %+v -> %+v", start, during)
		}
	}
	tt.Advance(terminalResizeDelay)
	large, _ := terminalread.PaintedGrid(s.term)
	if large.Rows <= start.Rows {
		t.Fatalf("resized viewport has %d rows, initially %d", large.Rows, start.Rows)
	}
	s.term.Feed([]byte(strings.Repeat("history\r\n", 120) + "prompt> 编辑"))
	tt.Frame()
	bottom, _ := terminalread.PaintedGrid(s.term)
	if bottom.First <= 1 {
		t.Fatalf("no scrollback in %+v", bottom)
	}
	tt.Scroll(100, 30, 0, -2000)
	scrolled, _ := terminalread.PaintedGrid(s.term)
	if scrolled.First >= bottom.First {
		t.Fatalf("viewport did not scroll: %+v -> %+v", bottom, scrolled)
	}
	if line, err := w.ActiveLine(); err != nil || line != "prompt> 编辑" {
		t.Fatalf("cursor row after resize and scroll = %q, %v", line, err)
	}
	tt.Frame()
	if kept, _ := terminalread.PaintedGrid(s.term); kept.First != scrolled.First {
		t.Fatalf("reading the cursor row moved the viewport: %+v -> %+v", scrolled, kept)
	}
	if text, err := w.ShellContent(); err != nil || strings.Count(text, "history") != 120 {
		t.Fatalf("resize/theme changes lost history, len=%d: %v", len(text), err)
	}
}
