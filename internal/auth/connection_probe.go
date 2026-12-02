package auth

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"cyros.com/shell/internal/config"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

var (
	ErrTestProtocol       = errors.New("SSH 协议握手失败，请确认目标端口运行 SSH 服务并检查服务器设置")
	ErrTestAuthentication = errors.New("SSH 认证失败，请检查用户名、凭据和服务器的认证设置")
	ErrTestCredential     = errors.New("无法使用所选 SSH 凭据")
)

// ConnectionTestResult retains completed stages even if a later stage fails.
// SSHIdentified means the peer sent an SSH identification line (interactive)
// or presented a host key (password/key); it does not imply the host key was
// trusted. CredentialsVerified requires both trust and credential acceptance.
type ConnectionTestResult struct {
	TCPReachable        bool
	SSHIdentified       bool
	CredentialsVerified bool
}

// TestConnectionStages tests the endpoint directly without opening a shell or
// running a command. If onTCP is non-nil, it is called synchronously with the
// actual remote address immediately after dial and before SSH work. Interactive
// profiles only check the SSH identification; no credentials are solicited.
func TestConnectionStages(ctx context.Context, p config.Profile, resolve PasswordResolver, onTCP func(string)) (ConnectionTestResult, error) {
	var result ConnectionTestResult
	if err := p.Validate(); err != nil {
		return result, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	address := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", address)
	if err != nil {
		return result, testConnectionError(ctx, errDial)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	result.TCPReachable = true
	if onTCP != nil {
		onTCP(conn.RemoteAddr().String())
	}
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return result, testConnectionError(ctx, ErrTestProtocol)
	}

	if p.AuthMethod() == config.AuthInteractive {
		if _, err := conn.Write([]byte("SSH-2.0-Go\r\n")); err != nil {
			return result, testConnectionError(ctx, ErrTestProtocol)
		}
		if err := readSSHIdentification(bufio.NewReaderSize(conn, 255)); err != nil {
			return result, testConnectionError(ctx, err)
		}
		result.SSHIdentified = true
		return result, ctx.Err()
	}
	clientUser := p.User
	if clientUser == "" {
		// A key profile, like OpenSSH, defaults to the local username.
		local, err := user.Current()
		if err != nil || local.Username == "" {
			return result, fmt.Errorf("%w：无法确定本地用户名，请填写 SSH 用户名", ErrTestCredential)
		}
		clientUser = local.Username
	}
	var identified atomic.Bool
	// Load known_hosts only once an SSH peer has presented a host key. The
	// verifier remains mandatory before any configured credential can be used.
	loadVerifier := sync.OnceValues(hostVerifier)
	client, verified := verifiedSSHConfig(clientUser, func(host string, remote net.Addr, key ssh.PublicKey) error {
		identified.Store(true)
		verify, err := loadVerifier()
		if err != nil {
			return err
		}
		return verify(host, remote, key)
	})
	usedCredential := false
	switch p.AuthMethod() {
	case config.AuthPassword, config.AuthConfigPassword:
		password := passwordAuth(ctx, p, resolve, verified)
		client.Auth = []ssh.AuthMethod{ssh.PasswordCallback(func() (string, error) {
			secret, err := password()
			usedCredential = err == nil
			return secret, err
		})}
	case config.AuthKey:
		client.Auth = []ssh.AuthMethod{ssh.PublicKeysCallback(func() ([]ssh.Signer, error) {
			if !verified() {
				return nil, ErrHostKey
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			signer, err := readTestIdentity(p.IdentityPath)
			if err != nil {
				return nil, err
			}
			usedCredential = true
			return []ssh.Signer{signer}, ctx.Err()
		})}
	}

	wire, _, _, err := ssh.NewClientConn(conn, address, client)
	result.SSHIdentified = identified.Load()
	if err != nil {
		return result, classifyConnectionTestError(ctx, err)
	}
	defer wire.Close()
	if err := ctx.Err(); err != nil {
		return result, err
	}
	if !usedCredential {
		return result, fmt.Errorf("%w：服务器未验证所选 SSH 凭据", ErrTestAuthentication)
	}
	result.CredentialsVerified = true
	return result, nil
}

// readSSHIdentification accepts bounded notice lines before a complete SSH 2
// identification. The identification (including newline) must fit 255 bytes.
func readSSHIdentification(r *bufio.Reader) error {
	for range 1024 {
		line, err := r.ReadSlice('\n')
		if err != nil {
			break
		}
		if !bytes.HasPrefix(line, []byte("SSH-")) {
			continue
		}
		version := bytes.TrimSuffix(bytes.TrimSuffix(line, []byte("\n")), []byte("\r"))
		for _, prefix := range []string{"SSH-2.0-", "SSH-1.99-"} {
			software, ok := bytes.CutPrefix(version, []byte(prefix))
			if !ok || len(software) == 0 || software[0] == ' ' {
				continue
			}
			valid := true
			for _, c := range software {
				if c < ' ' || c > '~' {
					valid = false
					break
				}
			}
			if valid {
				return nil
			}
		}
		break
	}
	return ErrTestProtocol
}

func testConnectionError(ctx context.Context, fallback error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	// The socket deadline can expire just before the context timer fires.
	if deadline, ok := ctx.Deadline(); ok && !time.Now().Before(deadline) {
		return context.DeadlineExceeded
	}
	return fallback
}

func classifyConnectionTestError(ctx context.Context, err error) error {
	var lookupErr *passwordLookupError
	for _, known := range []error{ErrUnknownHost, ErrHostKey, errKnownHosts} {
		if errors.Is(err, known) {
			return testConnectionError(ctx, known)
		}
	}
	switch {
	case errors.As(err, &lookupErr):
		return testConnectionError(ctx, fmt.Errorf("%w：%w", ErrTestCredential, lookupErr.error))
	case errors.Is(err, ErrTestCredential):
		// The reason is a safe local error, not SSH peer text.
		return testConnectionError(ctx, errors.Unwrap(err))
	case errors.Is(err, ErrTestAuthentication):
		return testConnectionError(ctx, ErrTestAuthentication)
	}
	// x/crypto has no typed client-auth exhaustion error. Match only its
	// own message after the outer handshake wrapper (never display raw errors).
	if cause := errors.Unwrap(err); cause != nil && strings.HasPrefix(cause.Error(), "ssh: unable to authenticate, attempted methods ") {
		return testConnectionError(ctx, ErrTestAuthentication)
	}
	return testConnectionError(ctx, ErrTestProtocol)
}

func readTestIdentity(path string) (ssh.Signer, error) {
	const maxIdentityBytes = 1 << 20
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxIdentityBytes {
		return nil, fmt.Errorf("%w：无法读取私钥文件", ErrTestCredential)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%w：无法读取私钥文件", ErrTestCredential)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxIdentityBytes+1))
	defer clear(data)
	if err != nil || len(data) > maxIdentityBytes {
		return nil, fmt.Errorf("%w：无法读取私钥文件", ErrTestCredential)
	}
	signer, err := ssh.ParsePrivateKey(data)
	if err != nil {
		var locked *ssh.PassphraseMissingError
		if errors.As(err, &locked) {
			return nil, fmt.Errorf("%w：私钥需要口令，请用交互式 SSH 验证", ErrTestCredential)
		}
		return nil, fmt.Errorf("%w：私钥格式无效或不受支持", ErrTestCredential)
	}
	return signer, nil
}

func verifiedSSHConfig(user string, verify ssh.HostKeyCallback) (*ssh.ClientConfig, func() bool) {
	var verified atomic.Bool
	return &ssh.ClientConfig{
		User: user,
		// Match OpenSSH's usual Ed25519-first order, excluding SHA-1 RSA.
		HostKeyAlgorithms: []string{
			ssh.CertAlgoED25519v01, ssh.CertAlgoECDSA256v01, ssh.CertAlgoECDSA384v01, ssh.CertAlgoECDSA521v01, ssh.CertAlgoRSASHA512v01, ssh.CertAlgoRSASHA256v01,
			ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoECDSA384, ssh.KeyAlgoECDSA521, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256,
		},
		HostKeyCallback: func(host string, remote net.Addr, key ssh.PublicKey) error {
			if verify == nil {
				return ErrUnknownHost
			}
			err := verify(host, remote, key)
			if err == nil {
				verified.Store(true)
				return nil
			}
			if errors.Is(err, errKnownHosts) {
				return errKnownHosts
			}
			var keyErr *knownhosts.KeyError
			if errors.Is(err, ErrUnknownHost) || (errors.As(err, &keyErr) && len(keyErr.Want) == 0) {
				return ErrUnknownHost
			}
			return ErrHostKey
		},
	}, verified.Load
}

type passwordLookupError struct{ error }

func passwordAuth(ctx context.Context, p config.Profile, resolve PasswordResolver, verified func() bool) func() (string, error) {
	var sent bool
	return func() (string, error) {
		if !verified() {
			return "", ErrHostKey
		}
		if sent {
			return "", errHandshake
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if resolve == nil {
			return "", ErrTestCredential
		}
		sent = true
		secret, err := resolve(p)
		defer clear(secret)
		if err != nil {
			return "", &passwordLookupError{err}
		}
		if len(secret) == 0 || len(secret) > maxPasswordBytes {
			return "", ErrTestCredential
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		return string(secret), nil
	}
}
