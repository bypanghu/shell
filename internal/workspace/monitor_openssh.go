package workspace

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"cyros.com/shell/internal/auth"
)

// One private socket per interactive SSH tab. Only that primary process may
// authenticate. ControlPersist=no ties the master to the terminal's lifetime.
type openSSHMonitor struct{ ssh, host, dir, socket string }

func newOpenSSHMonitor(command []string) ([]string, *openSSHMonitor, error) {
	if runtime.GOOS == "windows" || len(command) < 3 || command[len(command)-2] != "--" {
		return command, nil, errors.New("此 SSH 会话不支持连接复用")
	}
	// Keep the address short enough for OpenSSH's temporary socket suffix
	// even on macOS, where the AF_UNIX sun_path is only 104 bytes.
	dir, err := os.MkdirTemp("/tmp", "cyros-ssh-")
	if err != nil {
		return command, nil, err
	}
	m := &openSSHMonitor{ssh: command[0], host: command[len(command)-1], dir: dir, socket: filepath.Join(dir, "ctl")}
	primary := []string{m.ssh, "-o", "ControlMaster=yes", "-S", m.socket, "-o", "ControlPersist=no"}
	return append(primary, command[1:]...), m, nil
}

func (m *openSSHMonitor) Close() error { return os.RemoveAll(m.dir) }

func (m *openSSHMonitor) RunMonitor(ctx context.Context, command string) ([]byte, error) {
	// While the user is authenticating there is no socket. No authentication
	// decisions depend on this test: a disappearing socket must also be safe.
	if _, err := os.Stat(m.socket); err != nil {
		return nil, auth.ErrMonitorUnavailable
	}
	// Ignore config/forwards on the secondary client. If the socket is lost
	// OpenSSH normally falls back to a NEW connection: ProxyCommand=/usr/bin/false
	// makes that impossible, even in the race between stat and exec.
	cmd := exec.CommandContext(ctx, m.ssh, "-F", "/dev/null", "-S", m.socket,
		"-o", "ControlMaster=no", "-o", "BatchMode=yes", "-o", "ProxyCommand=/usr/bin/false",
		"-o", "ClearAllForwardings=yes", "-T", "-n", "--", m.host, command)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	// A mux client passes its output descriptor to the master. Killing the
	// short-lived client alone need not unblock a read on a stalled channel.
	stop := context.AfterFunc(ctx, func() { _ = stdout.Close() })
	defer stop()
	out, readErr := io.ReadAll(io.LimitReader(stdout, auth.MonitorMaxOutput+1))
	if readErr != nil || len(out) > auth.MonitorMaxOutput {
		_ = cmd.Process.Kill()
	}
	err = cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case len(out) > auth.MonitorMaxOutput:
		return nil, auth.ErrMonitorOutput
	case readErr != nil:
		return nil, readErr
	case err != nil:
		return nil, err
	}
	return out, nil
}
