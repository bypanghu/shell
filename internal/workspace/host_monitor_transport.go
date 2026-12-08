package workspace

import (
	"cyros.com/shell/internal/auth"
	"github.com/egoist/mygo/plugins/terminal"
)

// Never type diagnostics into the interactive PTY or resolve credentials again.
func (s *session) setupHostMonitor(opts *terminal.Options) func() {
	if s.address() == "" || s.source.verify {
		return nil
	}
	if conn, ok := opts.Conn.(*auth.Conn); ok {
		s.monitor.run = conn.RunMonitor
		return nil
	}
	if len(opts.Command) == 0 {
		return nil
	}
	primary, mux, _ := newOpenSSHMonitor(opts.Command)
	if mux != nil {
		opts.Command = primary
		s.monitor.run = mux.RunMonitor
		return func() { _ = mux.Close() }
	}
	return nil
}
