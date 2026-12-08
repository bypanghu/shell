package hostfiles

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

// OpenMux attaches strictly to the interactive tab's private control socket.
// ProxyCommand=false prevents OpenSSH from reconnecting if the socket vanishes.
func OpenMux(ctx context.Context, sshPath, host, socket string) (*Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := os.Stat(socket); err != nil {
		return nil, ErrUnavailable
	}
	cmd := exec.CommandContext(ctx, sshPath, "-F", "/dev/null", "-S", socket, "-o", "ControlMaster=no", "-o", "BatchMode=yes", "-o", "ProxyCommand=/usr/bin/false", "-o", "ClearAllForwardings=yes", "-T", "-s", "--", host, "sftp")
	// Use explicit descriptors. A mux master can retain its copies after the
	// child exits; close our read end on cancellation to unblock the handshake.
	in, win, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer in.Close()
	rout, out, err := os.Pipe()
	if err != nil {
		_ = win.Close()
		return nil, err
	}
	defer out.Close()
	cmd.Stdin, cmd.Stdout = in, out
	if err := cmd.Start(); err != nil {
		_ = win.Close()
		_ = rout.Close()
		return nil, err
	}
	_ = in.Close()
	_ = out.Close()
	go func() { _ = cmd.Wait() }()
	return OpenPipe(ctx, rout, win, func() error {
		_ = win.Close()
		_ = rout.Close()
		err := cmd.Process.Kill()
		if errors.Is(err, os.ErrProcessDone) {
			return nil
		}
		return err
	})
}
