package auth

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cyros.com/shell/internal/config"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestVerifiedSSHPasswordShell(t *testing.T) {
	p, host, tried := startTestSSH(t)
	known := filepath.Join(t.TempDir(), "known_hosts")
	write := func(hosts []string, key ssh.PublicKey) ssh.HostKeyCallback {
		t.Helper()
		if err := os.WriteFile(known, []byte(knownhosts.Line(hosts, key)+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		verify, err := knownhosts.New(known)
		if err != nil {
			t.Fatal(err)
		}
		return verify
	}
	address := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	var lookups int
	password := func(config.Profile) ([]byte, error) { lookups++; return []byte("test credential only"), nil }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	verify := write([]string{"other.invalid"}, host)
	if _, err := openPassword(ctx, p, verify, password, nil); !errors.Is(err, ErrUnknownHost) {
		t.Fatalf("unrecorded host: %v", err)
	}
	verify = write([]string{address}, testSigner(t).PublicKey())
	if _, err := openPassword(ctx, p, verify, password, nil); !errors.Is(err, ErrHostKey) {
		t.Fatalf("wrong host key: %v", err)
	}
	if lookups != 0 || tried.Load() != 0 {
		t.Fatal("password was used before host verification")
	}
	verify = write([]string{knownhosts.HashHostname(knownhosts.Normalize(address))}, host)
	if _, err := openPassword(ctx, p, verify, func(config.Profile) ([]byte, error) { return nil, ErrMissing }, nil); !errors.Is(err, ErrMissing) {
		t.Fatalf("missing credential not reported: %v", err)
	}
	var lines []string
	conn, err := openPassword(ctx, p, verify, password, func(line string) { lines = append(lines, line) })
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	trace := strings.Join(lines, "\n")
	for _, want := range []string{ssh.FingerprintSHA256(host), "KEX", "SSH 认证成功", "请求远端 PTY"} {
		if !strings.Contains(trace, want) {
			t.Errorf("missing SSH progress: %s", want)
		}
	}
	if strings.Contains(trace, "test credential only") {
		t.Fatal("password disclosed in SSH progress")
	}
	// Receipt of output and echo proves a usable shell stream, not just an
	// authenticated handshake. Cancellation of setup must not close it now.
	cancel()
	_ = conn.network.SetDeadline(time.Now().Add(3 * time.Second))
	if err := conn.Resize(100, 30); err != nil {
		t.Fatal(err)
	}
	message := []byte("hello from terminal\n")
	if _, err := conn.Write(message); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(message))
	if _, err := io.ReadFull(conn, got); err != nil || !bytes.Equal(got, message) {
		t.Fatalf("SSH shell did not echo input: %v", err)
	}
	if lookups != 1 || tried.Load() != 1 {
		t.Fatal("one host-verified password attempt expected")
	}
}

func TestEncryptedPasswordResolverAfterKnownHosts(t *testing.T) {
	p, host, tried := startTestSSH(t)
	p.Label, p.Color, p.Auth = "local test server", "#123456", config.AuthConfigPassword
	phrase := []byte("local encryption passphrase")
	defer clear(phrase)
	var err error
	p.EncryptedPassword, err = config.EncryptPassword(p, []byte("test credential only"), phrase)
	if err != nil {
		t.Fatal(err)
	}
	// Exercise the public entry point and its real known_hosts discovery.
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".ssh")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	known := filepath.Join(dir, "known_hosts")
	write := func(names []string, key ssh.PublicKey) {
		t.Helper()
		if err := os.WriteFile(known, []byte(knownhosts.Line(names, key)+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	resolve := ConfigPasswordResolver(phrase)
	var lookups int
	counted := func(p config.Profile) ([]byte, error) { lookups++; return resolve(p) }
	address := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	write([]string{"other.invalid"}, host)
	if _, err := OpenPassword(ctx, p, counted); !errors.Is(err, ErrUnknownHost) {
		t.Fatalf("unknown host did not block unlock: %v", err)
	}
	write([]string{address}, testSigner(t).PublicKey())
	if _, err := OpenPassword(ctx, p, counted); !errors.Is(err, ErrHostKey) {
		t.Fatalf("mismatched host key did not block unlock: %v", err)
	}
	write([]string{address}, host)
	if _, err := OpenPassword(ctx, p, ConfigPasswordResolver([]byte("wrong phrase"))); !errors.Is(err, config.ErrPasswordUnlock) {
		t.Fatalf("incorrect passphrase was not reported: %v", err)
	}
	if lookups != 0 || tried.Load() != 0 {
		t.Fatal("unexpected credential lookup or SSH password attempt")
	}
	conn, err := OpenPassword(ctx, p, counted)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if lookups != 1 || tried.Load() != 1 {
		t.Fatal("expected one successful lookup and password attempt")
	}
}

func TestPasswordHandshakeCancellation(t *testing.T) {
	l := listenTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		n, err := l.Accept()
		if err == nil {
			cancel() // halt while TCP is established but before SSH handshake
			defer n.Close()
			_, _ = io.Copy(io.Discard, n)
		}
	}()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	n, _ := strconv.Atoi(port)
	p := config.Profile{Host: "127.0.0.1", Port: n}
	if _, err := openPassword(ctx, p, nil, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation did not end connection attempt: %v", err)
	}
}

func TestCredentialLocatorBoundToDestination(t *testing.T) {
	p := config.Profile{Host: "example.test", Port: 22, User: "dev", CredentialID: NewCredentialID()}
	base := account(p)
	for _, modify := range []func(*config.Profile){
		func(p *config.Profile) { p.Host = "alternate.test" },
		func(p *config.Profile) { p.Port = 2222 },
		func(p *config.Profile) { p.User = "ops" },
		func(p *config.Profile) { p.CredentialID = NewCredentialID() },
	} {
		q := p
		modify(&q)
		if account(q) == base {
			t.Fatal("different endpoint or locator selected the same Keychain item")
		}
	}
	p.Label, p.Color = "renamed", "#223344"
	if account(p) != base {
		t.Fatal("renaming should not affect saved passwords")
	}
}

func listenTest(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	return l
}

func testSigner(t *testing.T) ssh.Signer {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func startTestSSH(t *testing.T) (config.Profile, ssh.PublicKey, *atomic.Int32) {
	t.Helper()
	l := listenTest(t)
	signer := testSigner(t)
	tried := new(atomic.Int32)
	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
		tried.Add(1)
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
			go serveTestSSH(n, cfg)
		}
	}()
	return config.Profile{Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, User: "test"}, signer.PublicKey(), tried
}

func serveTestSSH(n net.Conn, cfg *ssh.ServerConfig) {
	defer n.Close()
	_, channels, requests, err := ssh.NewServerConn(n, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(requests)
	for c := range channels {
		if c.ChannelType() != "session" {
			_ = c.Reject(ssh.UnknownChannelType, "not a session")
			continue
		}
		s, reqs, err := c.Accept()
		if err != nil {
			return
		}
		for r := range reqs {
			_ = r.Reply(r.Type == "pty-req" || r.Type == "shell" || r.Type == "window-change", nil)
			if r.Type == "shell" {
				go func() { _, _ = io.Copy(s, s) }()
			}
		}
	}
}

func TestTestConnection(t *testing.T) {
	p, host, _ := startTestSSH(t)
	p.Label, p.Color = "test-conn", "#123456"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Interactive mode checks TCP + SSH banner.
	interactive := p
	interactive.Auth = config.AuthInteractive
	if err := TestConnection(ctx, interactive, nil); err != nil {
		t.Fatalf("interactive test connection failed: %v", err)
	}

	// Config password mode verifies known_hosts + password auth.
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".ssh")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	address := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(knownhosts.Line([]string{address}, host)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	phrase := config.DeriveAppUnlockKey(filepath.Join(home, "settings.json"))
	enc := p
	enc.Auth = config.AuthConfigPassword
	var err error
	enc.EncryptedPassword, err = config.EncryptPassword(enc, []byte("test credential only"), phrase)
	if err != nil {
		t.Fatal(err)
	}
	if err := TestConnection(ctx, enc, ConfigPasswordResolver(phrase)); err != nil {
		t.Fatalf("encrypted password test connection failed: %v", err)
	}
	if err := TestConnection(ctx, enc, ConfigPasswordResolver([]byte("wrong-key"))); !errors.Is(err, config.ErrPasswordUnlock) {
		t.Fatalf("expected unlock failure, got %v", err)
	}
}
