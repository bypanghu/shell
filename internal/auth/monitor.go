package auth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"
)

// Monitoring commands share the terminal's authenticated connection: each runs
// on its own exec channel of the same client, without a PTY. A timeout or a
// cancellation tears down only that channel; the interactive shell's channel
// and the network connection under it are never closed from here.

const (
	// MonitorMaxOutput caps the standard output of one monitoring command.
	MonitorMaxOutput = 1 << 20
	// monitorTimeout bounds a command whose context carries no deadline.
	monitorTimeout = 30 * time.Second
)

var (
	ErrMonitorOutput      = errors.New("监控命令输出超过上限")
	ErrMonitorBusy        = errors.New("上一条监控命令尚未结束，已跳过本次")
	ErrMonitorUnavailable = errors.New("SSH 连接尚未建立或已结束，暂时无法执行监控命令")
)

// monitorGate admits one monitoring command per connection. The SSH library
// cannot interrupt a pending channel open or a stalled read, so a command that
// is stuck on an unresponsive server holds the gate until the connection ends;
// later polls fail at once instead of piling up goroutines.
type monitorGate struct{ held atomic.Bool }

// RunMonitor executes command on the same verified connection as the terminal
// and returns its standard output, at most MonitorMaxOutput bytes. The context
// bounds the command; without a deadline, monitorTimeout applies. A command
// fails with ErrMonitorBusy while an earlier one on this connection is still
// pending.
func (c *Conn) RunMonitor(ctx context.Context, command string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.client == nil {
		return nil, ErrMonitorUnavailable
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, monitorTimeout)
		defer cancel()
	}
	if !c.monitor.held.CompareAndSwap(false, true) {
		return nil, ErrMonitorBusy
	}
	type result struct {
		out []byte
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := c.execMonitor(ctx, command)
		c.monitor.held.Store(false)
		done <- result{out, err}
	}()
	select {
	case r := <-done:
		if err := ctx.Err(); err != nil { return nil, err }
		return r.out, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// execMonitor runs one command on a channel of its own. A poll that has been
// abandoned still stops its command instead of leaving it on the server.
func (c *Conn) execMonitor(ctx context.Context, command string) ([]byte, error) {
	s, err := c.client.NewSession() // waits for the server; ends with the connection
	if err != nil {
		return nil, monitorLinkError(err)
	}
	defer s.Close()
	stop := context.AfterFunc(ctx, func() {
		_ = s.Signal(ssh.SIGKILL)
		_ = s.Close()
	})
	defer stop()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := monitorOutput{limit: MonitorMaxOutput}
	s.Stdout, s.Stderr = &out, io.Discard
	if err := s.Run(command); err != nil {
		return nil, monitorLinkError(err)
	}
	if out.overflow {
		return nil, ErrMonitorOutput
	}
	return out.buf.Bytes(), nil
}

// monitorLinkError passes a command's own exit status on, and reports a
// connection that is gone.
func monitorLinkError(err error) error {
	var exit *ssh.ExitError
	var missing *ssh.ExitMissingError
	switch {
	case errors.As(err, &exit):
		return err
	case errors.As(err, &missing), errors.Is(err, io.EOF), errors.Is(err, net.ErrClosed):
		return ErrMonitorUnavailable
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return err
	default:
		return fmt.Errorf("无法在 SSH 连接上执行监控命令：%w", err)
	}
}

// monitorOutput keeps the first limit bytes of a command's standard output and
// lets the rest through, so the command is never blocked on a full window.
type monitorOutput struct {
	buf      bytes.Buffer
	limit    int
	overflow bool
}

func (o *monitorOutput) Write(p []byte) (int, error) {
	kept := min(max(o.limit-o.buf.Len(), 0), len(p))
	o.buf.Write(p[:kept])
	o.overflow = o.overflow || kept < len(p)
	return len(p), nil
}
