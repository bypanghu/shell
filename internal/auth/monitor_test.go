package auth

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"cyros.com/shell/internal/config"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestRunMonitorCancelKeepsShell(t *testing.T) {
	p, host := startSessionTestSSH(t, func(cmd string, s ssh.Channel) {
		if cmd == "sleep 1h" {
			return // Deliberately withhold exit-status until the client closes the channel.
		}
		_, _ = s.Write([]byte("load 0.1\n"))
		exitTestCommand(s, 0)
	}, false)
	conn := openMonitorTestConn(t, p, host)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := conn.RunMonitor(ctx, "sleep 1h"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("cancellation not reported: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("a stalled command held up its caller")
	}
	// The deadline ended the command's channel alone: the terminal is intact.
	shellEcho(t, conn, "after cancel\n")
	// Once that channel is closed the gate is free, and the next command runs
	// on the same connection as before.
	poll, pollCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer pollCancel()
	for {
		out, err := conn.RunMonitor(poll, "uptime")
		if !errors.Is(err, ErrMonitorBusy) {
			if err != nil || string(out) != "load 0.1\n" {
				t.Fatalf("poll after cancel: %q, %v", out, err)
			}
			break
		}
		select {
		case <-poll.Done():
			t.Fatal("cancelled command kept the gate")
		case <-time.After(20 * time.Millisecond):
		}
	}
	// With no deadline of its own a command is still bounded.
	_ = conn.Close()
	if _, err := conn.RunMonitor(poll, "uptime"); !errors.Is(err, ErrMonitorUnavailable) {
		t.Fatalf("closed connection: %v", err)
	}
	if _, err := (&Conn{}).RunMonitor(poll, "uptime"); !errors.Is(err, ErrMonitorUnavailable) {
		t.Fatalf("connection without a client: %v", err)
	}
}

func TestRunMonitorStalledSessionHoldsGate(t *testing.T) {
	// The server accepts the shell's session and never answers another open:
	// NewSession then waits until the connection itself ends.
	p, host := startSessionTestSSH(t, nil, true)
	conn := openMonitorTestConn(t, p, host)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if _, err := conn.RunMonitor(ctx, "uptime"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stalled open not bounded: %v", err)
	}
	shellEcho(t, conn, "shell is fine\n")
	// Repeated polls fail at once; none of them piles up behind the stalled one.
	for i := 0; i < 3; i++ {
		if _, err := conn.RunMonitor(context.Background(), "uptime"); !errors.Is(err, ErrMonitorBusy) {
			t.Fatalf("poll %d behind a stalled one: %v", i, err)
		}
	}
	_ = conn.Close()
	timeout := time.After(5 * time.Second)
	for conn.monitor.held.Load() {
		select {
		case <-timeout:
			t.Fatal("closed connection did not release the stalled poll")
		case <-time.After(10 * time.Millisecond):
		}
	}
	poll, pollCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer pollCancel()
	if _, err := conn.RunMonitor(poll, "uptime"); !errors.Is(err, ErrMonitorUnavailable) {
		t.Fatalf("closed connection: %v", err)
	}
}

// openMonitorTestConn opens a verified shell exactly as the application does.
func openMonitorTestConn(t *testing.T, p config.Profile, host ssh.PublicKey) *Conn {
	t.Helper()
	known := filepath.Join(t.TempDir(), "known_hosts")
	address := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	if err := os.WriteFile(known, []byte(knownhosts.Line([]string{address}, host)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	verify, err := knownhosts.New(known)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	password := func(config.Profile) ([]byte, error) { return []byte("test credential only"), nil }
	conn, err := openPassword(ctx, p, verify, password, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// shellEcho proves the interactive stream is intact: what is typed comes back.
func shellEcho(t *testing.T, conn *Conn, message string) {
	t.Helper()
	_ = conn.network.SetDeadline(time.Now().Add(5 * time.Second))
	defer func() { _ = conn.network.SetDeadline(time.Time{}) }()
	if _, err := conn.Write([]byte(message)); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(message))
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != message {
		t.Fatalf("shell did not echo %q: %q, %v", message, got, err)
	}
}

func exitTestCommand(s ssh.Channel, code uint32) {
	_, _ = s.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{code}))
	_ = s.Close()
}

// startSessionTestSSH is startTestSSH whose sessions also run "exec". With
// stall, every session channel after the first on a connection stays unopened.
func startSessionTestSSH(t *testing.T, exec func(string, ssh.Channel), stall bool) (config.Profile, ssh.PublicKey) {
	t.Helper()
	l := listenTest(t)
	signer := testSigner(t)
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		if c.User() != "test" || string(password) != "test credential only" {
			return nil, errors.New("credentials rejected")
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	go func() {
		for {
			n, err := l.Accept()
			if err != nil {
				return
			}
			go serveSessionTestSSH(n, cfg, exec, stall)
		}
	}()
	return config.Profile{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, User: "test"}, signer.PublicKey()
}

func serveSessionTestSSH(n net.Conn, cfg *ssh.ServerConfig, exec func(string, ssh.Channel), stall bool) {
	defer n.Close()
	_, channels, requests, err := ssh.NewServerConn(n, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)
	var sessions atomic.Int32
	for c := range channels {
		if c.ChannelType() != "session" {
			_ = c.Reject(ssh.UnknownChannelType, "not a session")
			continue
		}
		if stall && sessions.Add(1) > 1 {
			continue // never accepted: the client's open stays pending
		}
		s, reqs, err := c.Accept()
		if err != nil {
			return
		}
		go func() {
			for r := range reqs {
				switch r.Type {
				case "pty-req", "window-change", "shell":
					_ = r.Reply(true, nil)
					if r.Type == "shell" {
						go func() { _, _ = io.Copy(s, s) }()
					}
				case "subsystem":
					var req struct{ Name string }
					ok := ssh.Unmarshal(r.Payload, &req) == nil && req.Name == "sftp" && exec != nil
					_ = r.Reply(ok, nil)
					if ok {
						go exec("subsystem:sftp", s)
					}
				case "exec":
					var req struct{ Command string }
					_ = ssh.Unmarshal(r.Payload, &req)
					_ = r.Reply(true, nil)
					if exec == nil {
						exitTestCommand(s, 127)
					} else {
						go exec(req.Command, s)
					}
				default:
					_ = r.Reply(false, nil)
				}
			}
		}()
	}
}
