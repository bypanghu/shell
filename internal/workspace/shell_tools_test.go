package workspace

import (
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/egoist/mygo/plugins/terminal"
)

func toolSession(t *testing.T, output string) *session {
	t.Helper()
	local, peer := net.Pipe()
	t.Cleanup(func() { peer.Close(); local.Close() })
	term, err := terminal.New(terminal.Options{Conn: local})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { term.Close() })
	term.Feed([]byte(output))
	return &session{term: term}
}

func TestShellToolsScrollbackAndAlternateScreen(t *testing.T) {
	w := &workspace{active: toolSession(t, "")}
	term := w.active.term
	term.Resize(10, 3)
	term.Feed([]byte("history\r\nsecond\r\nthird\r\n1234567890wrap"))
	if got, err := w.ActiveLine(); err != nil || got != "wrap" {
		t.Fatalf("wrapped cursor row = %q, %v", got, err)
	}
	if got, err := w.ShellContent(); err != nil || !strings.Contains(got, "history\nsecond\nthird\n1234567890wrap") {
		t.Fatalf("scrollback content = %q, %v", got, err)
	}
	term.Feed([]byte("\x1b[?1049h\x1b[Htop\r\neditor\r\nbottom\x1b[A"))
	if got, err := w.ActiveLine(); err != nil || got != "editor" {
		t.Fatalf("alternate screen cursor row = %q, %v", got, err)
	}
	term.Feed([]byte("\x1b[?1049l"))
	if got, err := w.ActiveLine(); err != nil || got != "wrap" {
		t.Fatalf("restored cursor row = %q, %v", got, err)
	}
}

func TestShellToolsFollowActiveSession(t *testing.T) {
	w := &workspace{}
	for _, read := range []func() (string, error){w.ActiveLine, w.ShellContent} {
		if _, err := read(); !errors.Is(err, ErrNoActiveShell) {
			t.Fatalf("no active shell: got %v", err)
		}
	}
	// The cursor ends on the second row, not on the last nonempty row.
	w.active = toolSession(t, "first\r\nstale\r\nbelow\x1b[A\r\x1b[2K\x1b[31m当前\x1b[0m")
	if got, err := w.ActiveLine(); err != nil || got != "当前" {
		t.Fatalf("active line = %q, %v", got, err)
	}
	if got, err := w.ShellContent(); err != nil || strings.TrimRight(got, "\n") != "first\n当前\nbelow" {
		t.Fatalf("content = %q, %v", got, err)
	}
	w.active = toolSession(t, "other\r\n")
	if got, err := w.ActiveLine(); err != nil || got != "" {
		t.Fatalf("blank active line = %q, %v", got, err)
	}
	if got, err := w.ShellContent(); err != nil || strings.TrimRight(got, "\n") != "other" {
		t.Fatalf("switched content = %q, %v", got, err)
	}
}
