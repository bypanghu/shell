package workspace

import (
	"context"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/hostfiles"
	"github.com/egoist/mygo/plugins/terminal"
)

// Monitoring and file operations use sibling channels of the terminal's SSH
// connection. Neither feature writes to the PTY or resolves credentials again.
func (s *session) setupSSHChannels(opts *terminal.Options) func() {
	if s.address() == "" || s.source.verify {
		return nil
	}
	if conn, ok := opts.Conn.(*auth.Conn); ok {
		s.openFiles = conn.OpenFiles
		s.monitor.run = conn.RunMonitor
		return nil
	}
	if len(opts.Command) == 0 {
		return nil
	}
	primary, mux, _ := newOpenSSHMonitor(opts.Command)
	if mux != nil {
		opts.Command = primary
		s.openFiles = func(ctx context.Context) (*hostfiles.Client, error) {
			return hostfiles.OpenMux(ctx, mux.ssh, mux.host, mux.socket)
		}
		s.monitor.run = mux.RunMonitor
		return func() { _ = mux.Close() }
	}
	return nil
}
