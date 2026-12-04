package workspace

import (
	"errors"
	"strings"
	"testing"
)

func TestShellInput(t *testing.T) {
	s, peer := testTerminal(t, terminalPreferencesOf(defaultTerminalSettings()))
	s.id = 7
	w := &workspace{active: s, sessions: []*session{s}}
	id, err := w.ActiveSessionID()
	if err != nil || id != s.id {
		t.Fatalf("target = %d, %v", id, err)
	}
	notCalled := func(*session) (bool, error) { t.Fatal("unexpected confirmation"); return false, nil }
	for _, invalid := range []string{"", "  ", "ls\r", "a\nb", "\x1b[201~", "\t", "\xff", "\u202e", strings.Repeat("a", 4097)} {
		if err := w.confirmCommandInput(id, invalid, notCalled); !errors.Is(err, ErrInvalidCommand) {
			t.Fatalf("accepted invalid input %q: %v", invalid, err)
		}
	}
	if err := w.confirmCommandInput(8, "pwd", notCalled); !errors.Is(err, ErrShellInputTarget) {
		t.Fatalf("unknown target: %v", err)
	}
	const command = "printf '你好'"
	if err := w.confirmCommandInput(id, command, func(*session) (bool, error) { return false, nil }); !errors.Is(err, ErrShellInputCanceled) {
		t.Fatalf("cancel = %v", err)
	}
	if err := w.confirmCommandInput(id, command, func(*session) (bool, error) { w.page = "hosts"; return true, nil }); !errors.Is(err, ErrShellInputTarget) {
		t.Fatalf("stale confirmation = %v", err)
	}
	w.page = ""
	s.term.Feed([]byte("\x1b[?2004h"))
	if err := w.confirmCommandInput(id, command, func(got *session) (bool, error) { return got == s, nil }); err != nil {
		t.Fatalf("consented input: %v", err)
	}
	readTerminalInput(t, peer, "\x1b[200~"+command+"\x1b[201~")
	if err := peer.Close(); err != nil {
		t.Fatal(err)
	}
	awaitExit(t, s)
	if err := w.confirmCommandInput(id, command, notCalled); !errors.Is(err, ErrShellInputTarget) {
		t.Fatalf("exited target = %v", err)
	}
}
