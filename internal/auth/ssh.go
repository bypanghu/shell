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

	const (
		unchecked uint32 = iota
		verified
		unknown
		wrongKey
	)
	// The SSH transport can run the host callback again during rekeying.
	// Only the initial result is used for gating password retrieval.
	var hostStatus atomic.Uint32
	var lookupErr error
	var sent bool
	clientConfig := &ssh.ClientConfig{
		User: p.User,
		// Match OpenSSH's usual Ed25519-first order, excluding SHA-1 RSA.
		HostKeyAlgorithms: []string{
			ssh.CertAlgoED25519v01, ssh.CertAlgoECDSA256v01, ssh.CertAlgoECDSA384v01, ssh.CertAlgoECDSA521v01, ssh.CertAlgoRSASHA512v01, ssh.CertAlgoRSASHA256v01,
			ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256,
		},
		HostKeyCallback: func(host string, remote net.Addr, key ssh.PublicKey) error {
			err := verify(host, remote, key)
			if hostStatus.Load() == unchecked {
				result := verified
				if err != nil {
					result = wrongKey
					var keyErr *knownhosts.KeyError
					if errors.As(err, &keyErr) && len(keyErr.Want) == 0 {
						result = unknown
					}
				}
				hostStatus.CompareAndSwap(unchecked, result)
			}
			return err
		},
		Auth: []ssh.AuthMethod{ssh.PasswordCallback(func() (string, error) {
			if hostStatus.Load() != verified || sent || ctx.Err() != nil {
				return "", errHandshake
			}
			sent = true
			secret, err := resolve(p)
			defer clear(secret)
			if err != nil {
				lookupErr = err
				return "", errHandshake
			}
			if len(secret) == 0 || len(secret) > maxPasswordBytes {
				return "", errHandshake
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return string(secret), nil
		})},
	}
	// No remote error text is returned: an SSH peer can put arbitrary bytes
	// in its errors, including a password it just received.
	wire, incoming, reqs, err := ssh.NewClientConn(netConn, address, clientConfig)
	if err != nil {
		switch {
		case ctx.Err() != nil:
			return nil, ctx.Err()
		case hostStatus.Load() == unknown:
			return nil, ErrUnknownHost
		case hostStatus.Load() == wrongKey:
			return nil, ErrHostKey
		case lookupErr != nil:
			return nil, lookupErr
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
