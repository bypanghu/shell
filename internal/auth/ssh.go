package auth

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"cyros.com/shell/internal/config"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

var (
	ErrUnknownHost = errors.New("尚未验证服务器指纹，请先用交互式 SSH 核对并保存指纹")
	ErrHostKey     = errors.New("服务器指纹与 known_hosts 记录不符或已撤销；已阻止连接")
	errKnownHosts  = errors.New("无法读取 SSH known_hosts，请检查文件")
	errHandshake   = errors.New("SSH 握手或密码认证失败，请检查 SSH 密码和服务器的认证设置")
	errDial        = errors.New("无法连接到 SSH 服务器，请检查主机、端口和网络")
	errSession     = errors.New("SSH 服务器未能启动终端会话")
)

// PasswordResolver returns an owned password slice for OpenPassword to clear.
// It is called at most once, and only after successful host key verification.
// Any error it returns must be safe to show to the user.
type PasswordResolver func(config.Profile) ([]byte, error)

// ConfigPasswordResolver prepares an unlock without deriving a key or reading
// the password. The caller owns passphrase and should clear it after OpenPassword
// returns; do not modify it concurrently with the resolver.
func ConfigPasswordResolver(passphrase []byte) PasswordResolver {
	return func(p config.Profile) ([]byte, error) { return config.DecryptPassword(p, passphrase) }
}

// TestConnection runs the same checks without reporting progress.
func TestConnection(ctx context.Context, p config.Profile, resolve PasswordResolver) error {
	_, err := TestConnectionStages(ctx, p, resolve, nil)
	return err
}

// OpenPassword opens a verified SSH shell with only password authentication.
// It deliberately does not execute SSH configuration directives or use agents.
func OpenPassword(ctx context.Context, p config.Profile, resolve PasswordResolver) (*Conn, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	switch p.AuthMethod() {
	case config.AuthPassword, config.AuthConfigPassword:
	default:
		return nil, errHandshake
	}
	if resolve == nil {
		return nil, errHandshake
	}
	check, err := hostVerifier()
	if err != nil {
		return nil, err
	}
	return openPassword(ctx, p, check, resolve)
}

func hostVerifier() (ssh.HostKeyCallback, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, errKnownHosts
	}
	var files []string
	for _, path := range []string{filepath.Join(home, ".ssh", "known_hosts"), filepath.Join(home, ".ssh", "known_hosts2"), "/etc/ssh/ssh_known_hosts", "/etc/ssh/ssh_known_hosts2"} {
		info, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() {
			return nil, errKnownHosts
		}
		files = append(files, path)
	}
	if len(files) == 0 {
		return nil, ErrUnknownHost
	}
	check, err := knownhosts.New(files...)
	if err != nil {
		return nil, errKnownHosts
	}
	return check, nil
}

func openPassword(ctx context.Context, p config.Profile, verify ssh.HostKeyCallback, resolve PasswordResolver) (*Conn, error) {
	const timeout = 15 * time.Second
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	address := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	netConn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errDial
	}
	stop := context.AfterFunc(ctx, func() { _ = netConn.Close() })
	success := false
	defer func() {
		stop()
		if !success {
			_ = netConn.Close()
		}
	}()
	deadline, _ := ctx.Deadline()
	if err := netConn.SetDeadline(deadline); err != nil {
		return nil, errDial
	}

	clientConfig, verified := verifiedSSHConfig(p.User, verify)
	clientConfig.Auth = []ssh.AuthMethod{ssh.PasswordCallback(passwordAuth(ctx, p, resolve, verified))}
	// No remote error text is returned: an SSH peer can put arbitrary bytes
	// in its errors, including a password it just received.
	wire, incoming, reqs, err := ssh.NewClientConn(netConn, address, clientConfig)
	if err != nil {
		var lookupErr *passwordLookupError
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case errors.Is(err, ErrUnknownHost):
			return nil, ErrUnknownHost
		case errors.Is(err, ErrHostKey):
			return nil, ErrHostKey
		case errors.Is(err, errKnownHosts):
			return nil, errKnownHosts
		case errors.As(err, &lookupErr):
			return nil, lookupErr.error
		default:
			return nil, errHandshake
		}
	}
	client := ssh.NewClient(wire, incoming, reqs)
	s, err := client.NewSession()
	if err != nil {
		return nil, setupError(ctx)
	}
	input, err := s.StdinPipe()
	if err != nil {
		return nil, setupError(ctx)
	}
	output, err := s.StdoutPipe()
	if err != nil {
		return nil, setupError(ctx)
	}
	if err := s.RequestPty("xterm-256color", 24, 80, nil); err != nil {
		return nil, setupError(ctx)
	}
	if err := s.Shell(); err != nil {
		return nil, setupError(ctx)
	}
	if !stop() || ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err := netConn.SetDeadline(time.Time{}); err != nil {
		return nil, errSession
	}
	success = true
	return &Conn{reader: output, writer: input, session: s, network: netConn}, nil
}

func setupError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errSession
}

// Conn is a terminal stream. Close the TCP transport directly so a stalled
// server cannot hold up terminal teardown. The SSH library drains stderr;
// with a PTY, shells route both standard output and error to the PTY stream.
type Conn struct {
	reader  io.Reader
	writer  io.Writer
	session *ssh.Session
	network net.Conn
}

func (c *Conn) Read(p []byte) (int, error)  { return c.reader.Read(p) }
func (c *Conn) Write(p []byte) (int, error) { return c.writer.Write(p) }
func (c *Conn) Close() error                { return c.network.Close() }
func (c *Conn) Resize(cols, rows int) error { return c.session.WindowChange(rows, cols) }
