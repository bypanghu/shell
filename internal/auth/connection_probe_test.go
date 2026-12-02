package auth

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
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

func TestConnectionStagesTCP(t *testing.T) {
	for _, tc := range []struct {
		name, response                    string
		closeListener, cancel, identified bool
		want                              error
	}{
		{name: "closed port", closeListener: true, want: errDial},
		{name: "not SSH", response: "HTTP/1.0 200 OK\r\n", want: ErrTestProtocol},
		{name: "invalid version", response: "SSH-1.5-legacy\r\n", want: ErrTestProtocol},
		{name: "truncated banner", response: "SSH-2.0", want: ErrTestProtocol},
		{name: "SSH with notice", response: "Local test notice\r\nSSH-2.0-local\r\n", identified: true},
		{name: "cancellation after TCP", cancel: true, want: context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := listenTest(t)
			p := probeProfile(l, config.AuthInteractive)
			var tcpReported atomic.Bool
			gotProgress := make(chan bool, 1)
			if tc.closeListener {
				_ = l.Close()
			} else {
				go func() {
					conn, err := l.Accept()
					if err != nil {
						return
					}
					defer conn.Close()
					_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
					if _, err := bufio.NewReader(conn).ReadString('\n'); err == nil {
						gotProgress <- tcpReported.Load()
						_, _ = io.WriteString(conn, tc.response)
					}
				}()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			result, err := TestConnectionStages(ctx, p, nil, func(remote string) {
				if remote != l.Addr().String() || tcpReported.Swap(true) {
					t.Errorf("unexpected TCP progress: %q", remote)
				}
				if tc.cancel {
					cancel()
				}
			})
			want := ConnectionTestResult{TCPReachable: !tc.closeListener, SSHIdentified: tc.identified}
			if !errors.Is(err, tc.want) || result != want || tcpReported.Load() != want.TCPReachable {
				t.Fatalf("result=%+v err=%v, want %+v and %v", result, err, want, tc.want)
			}
			if !tc.closeListener && !tc.cancel && !<-gotProgress {
				t.Fatal("SSH traffic preceded TCP progress callback")
			}
		})
	}
}

func TestConnectionStagesPassword(t *testing.T) {
	p, host, tried := startTestSSH(t)
	p.Label, p.Color, p.Auth, p.CredentialID = "probe", "#123456", config.AuthPassword, NewCredentialID()
	write := probeKnownHosts(t)
	address := net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
	for _, tc := range []struct {
		name, password    string
		hosts             []string
		key               ssh.PublicKey
		providerErr, want error
		lookups, attempts int32
	}{
		{name: "unknown key", hosts: []string{"other.invalid"}, key: host, want: ErrUnknownHost},
		{name: "mismatch", hosts: []string{address}, key: testSigner(t).PublicKey(), want: ErrHostKey},
		{name: "provider failure", hosts: []string{address}, key: host, providerErr: ErrMissing, want: ErrTestCredential, lookups: 1},
		{name: "incorrect password", hosts: []string{address}, key: host, password: "wrong", want: ErrTestAuthentication, lookups: 1, attempts: 1},
		{name: "accepted password", hosts: []string{address}, key: host, password: "test credential only", lookups: 1, attempts: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write(knownhosts.Line(tc.hosts, tc.key))
			base := tried.Load()
			var lookups int32
			secret := []byte(tc.password)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			result, err := TestConnectionStages(ctx, p, func(config.Profile) ([]byte, error) {
				lookups++
				return secret, tc.providerErr
			}, nil)
			want := ConnectionTestResult{TCPReachable: true, SSHIdentified: true, CredentialsVerified: tc.want == nil}
			if !errors.Is(err, tc.want) || result != want {
				t.Fatalf("result=%+v err=%v, want %+v and %v", result, err, want, tc.want)
			}
			if lookups != tc.lookups || tried.Load()-base != tc.attempts {
				t.Fatalf("lookups=%d attempts=%d, want %d/%d", lookups, tried.Load()-base, tc.lookups, tc.attempts)
			}
			if tc.providerErr != nil && !errors.Is(err, tc.providerErr) {
				t.Fatalf("lost safe provider error: %v", err)
			}
			if lookups > 0 && strings.Trim(string(secret), "\x00") != "" {
				t.Fatal("password slice was not cleared")
			}
		})
	}
}

func TestConnectionStagesKeyAndNoAuth(t *testing.T) {
	write := probeKnownHosts(t)
	for _, noAuth := range []bool{false, true} {
		l := listenTest(t)
		p, host := probeProfile(l, config.AuthKey), testSigner(t)
		write(knownhosts.Line([]string{l.Addr().String()}, host.PublicKey()))
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		key, err := ssh.NewPublicKey(pub)
		if err != nil {
			t.Fatal(err)
		}
		block, err := ssh.MarshalPrivateKey(priv, "loopback test key")
		if err != nil {
			t.Fatal(err)
		}
		p.IdentityPath = filepath.Join(t.TempDir(), "id_ed25519")
		if err := os.WriteFile(p.IdentityPath, pem.EncodeToMemory(block), 0600); err != nil {
			t.Fatal(err)
		}
		cfg := &ssh.ServerConfig{NoClientAuth: noAuth, PublicKeyCallback: func(c ssh.ConnMetadata, got ssh.PublicKey) (*ssh.Permissions, error) {
			if c.User() != p.User || string(got.Marshal()) != string(key.Marshal()) {
				return nil, errors.New("test key rejected")
			}
			return nil, nil
		}}
		cfg.AddHostKey(host)
		openedSession := make(chan bool, 1)
		go func() {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
			_, channels, requests, err := ssh.NewServerConn(conn, cfg)
			if err != nil {
				return
			}
			go ssh.DiscardRequests(requests)
			_, opened := <-channels
			openedSession <- opened
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		result, err := TestConnectionStages(ctx, p, nil, nil)
		var wantErr error
		if noAuth {
			wantErr = ErrTestAuthentication
		}
		want := ConnectionTestResult{TCPReachable: true, SSHIdentified: true, CredentialsVerified: !noAuth}
		if !errors.Is(err, wantErr) || result != want {
			cancel()
			t.Fatalf("no auth=%v: result=%+v err=%v, want %+v and %v", noAuth, result, err, want, wantErr)
		}
		select {
		case opened := <-openedSession:
			if opened {
				t.Error("connection test opened an SSH channel")
			}
		case <-ctx.Done():
			t.Error("connection test did not close promptly")
		}
		cancel()
	}
}

func probeProfile(l net.Listener, method string) config.Profile {
	return config.Profile{Label: "loopback", Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, User: "test", Color: "#123456", Auth: method}
}

func probeKnownHosts(t *testing.T) func(string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".ssh")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	return func(line string) {
		if err := os.WriteFile(filepath.Join(dir, "known_hosts"), []byte(line+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
}
