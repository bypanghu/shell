package workspace

import (
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestShellInput(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("drives the simulated native alert")
	}
	local, peer := net.Pipe()
	defer peer.Close()
	term, err := terminal.New(terminal.Options{Conn: local})
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	s := &session{id: 7, name: "Test", term: term}
	w := &workspace{active: s}
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node { w.cx = cx; return core.View{} })
	id, err := w.ActiveSessionID()
	if err != nil || id != s.id {
		t.Fatalf("target = %d, %v", id, err)
	}
	pending := errors.New("pending")
	var result error
	request := func(id int, command string) {
		result = pending
		app.Post(func() { w.RequestCommandInput(id, command, func(err error) { result = err }) })
		app.Settle()
	}
	for _, invalid := range []string{"", "  ", "ls\r", "a\nb", "\x1b[201~", "\t", "\xff", string(rune(0x202e)), strings.Repeat("a", 4097)} {
		request(id, invalid)
		if !errors.Is(result, ErrInvalidCommand) {
			t.Fatalf("accepted invalid input: %v", result)
		}
	}
	request(8, "pwd")
	if !errors.Is(result, ErrShellInputTarget) {
		t.Fatalf("unknown target: %v", result)
	}
	const command = "printf '你好'"
	request(id, command)
	if dialogs := app.Alerts(); result != pending || len(dialogs) != 1 || !strings.Contains(dialogs[0].Message, command) || !strings.Contains(dialogs[0].Title, "#7") {
		t.Fatalf("confirmation = %+v, result = %v", dialogs, result)
	}
	app.Answer(0)
	if !errors.Is(result, ErrShellInputCanceled) {
		t.Fatalf("cancel = %v", result)
	}
	request(id, command)
	app.Post(func() { w.active = nil })
	app.Settle()
	app.Answer(1)
	if !errors.Is(result, ErrShellInputTarget) {
		t.Fatalf("stale confirmation = %v", result)
	}
	app.Post(func() { w.active = s })
	app.Settle()
	term.Feed([]byte("\x1b[?2004h"))
	request(id, command)
	app.Answer(1)
	if result != nil {
		t.Fatalf("accepted input: %v", result)
	}
	want := "\x1b[200~" + command + "\x1b[201~"
	if err := peer.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(want))
	if _, err := io.ReadFull(peer, got); err != nil || string(got) != want {
		t.Fatalf("shell input = %q, %v; want %q", got, err, want)
	}
}
