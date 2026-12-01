package workspace

import (
	"strings"
	"testing"

	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/terminalread"
	"github.com/nsgo-dev/nsgo/core"
)

func TestTerminalResizeBurst(t *testing.T) {
	app, term, _, _ := startTerminalView(t, config.Defaults())
	cols, rows := term.Size()
	term.Feed([]byte("prior output\r\nprompt> editing"))
	for _, size := range []core.Size{{Width: 280, Height: 190}, {Width: 640, Height: 340}, {Width: 300, Height: 210}, {Width: 620, Height: 480}} {
		app.Resize(size.Width, size.Height)
		app.Advance(terminalResizeDelay / 4)
		if x, y := term.Size(); x != cols || y != rows {
			t.Fatalf("intermediate grid %dx%d during drag, want %dx%d", x, y, cols, rows)
		}
	}
	app.Advance(terminalResizeDelay)
	if x, y := term.Size(); x <= cols || y <= rows {
		t.Fatalf("grid did not grow to final size: %dx%d", x, y)
	}
	if line, err := terminalread.ActiveLine(term); err != nil || line != "prompt> editing" {
		t.Fatalf("cursor row after resize: %q, %v", line, err)
	}
	if text := term.Text(); strings.Count(text, "prior output") != 1 || strings.Count(text, "prompt> editing") != 1 {
		t.Fatalf("buffer after resize: %q", text)
	}
}
