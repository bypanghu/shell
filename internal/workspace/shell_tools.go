package workspace

import (
	"errors"

	"cyros.com/shell/internal/terminalread"
)

// ShellTools operates on the selected session on the workspace UI goroutine.
// Capture ActiveSessionID alongside the context before starting background work;
// post the input request back to that workspace with the captured ID.
type ShellTools interface {
	ActiveSessionID() (int, error)
	RequestCommandInput(sessionID int, command string, done func(error))
	ActiveLine() (string, error)
	ShellContent() (string, error)
}

var _ ShellTools = (*workspace)(nil)

var ErrNoActiveShell = errors.New("没有活动的终端会话")

func (w *workspace) ActiveLine() (string, error) {
	if w.active == nil || w.active.term == nil {
		return "", ErrNoActiveShell
	}
	return terminalread.ActiveLine(w.active.term)
}

func (w *workspace) ShellContent() (string, error) {
	if w.active == nil || w.active.term == nil {
		return "", ErrNoActiveShell
	}
	return w.active.term.Text(), nil
}
