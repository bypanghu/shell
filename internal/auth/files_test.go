package auth

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"cyros.com/shell/internal/hostfiles"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

func TestSFTPUsesShellConnection(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "example.txt")
	if err := os.WriteFile(name, []byte("remote text"), 0600); err != nil {
		t.Fatal(err)
	}
	p, host := startSessionTestSSH(t, func(request string, ch ssh.Channel) {
		defer ch.Close()
		if request != "subsystem:sftp" {
			return
		}
		srv := sftp.NewRequestServer(ch, sftp.InMemHandler())
		defer srv.Close()
		_ = srv.Serve()
	}, false)
	conn := openMonitorTestConn(t, p, host)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	files, err := conn.OpenFiles(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	if err := files.Upload(ctx, name, "/example.txt", nil); err != nil {
		t.Fatal(err)
	}
	text, err := files.ReadText(ctx, "/example.txt")
	if err != nil || text != "remote text" {
		t.Fatalf("read over subsystem: %q, %v", text, err)
	}
	cancel()
	shellEcho(t, conn, "shell after closing SFTP\n")
}

// Exercise the actual system client's subsystem arguments and passed pipe FDs.
func TestSFTPOpenSSHControlSocket(t *testing.T) {
	sshPath, err := exec.LookPath("ssh")
	if err != nil {
		t.Skip("OpenSSH not installed")
	}
	listener := listenTest(t)
	signer := testSigner(t)
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(signer)
	go func() {
		// Accept only one connection: the SFTP operation must reuse the master.
		conn, err := listener.Accept()
		if err == nil {
			serveSessionTestSSH(conn, cfg, func(_ string, ch ssh.Channel) {
				srv := sftp.NewRequestServer(ch, sftp.InMemHandler())
				defer srv.Close()
				_ = srv.Serve()
			}, false)
		}
	}()
	addr := listener.Addr().(*net.TCPAddr)
	known := filepath.Join(t.TempDir(), "known_hosts")
	if err := os.WriteFile(known, []byte(knownhosts.Line([]string{addr.String()}, signer.PublicKey())+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	// Darwin's UNIX socket paths must be short, including OpenSSH's suffix.
	dir, err := os.MkdirTemp("/tmp", "cyros-mux-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	socket := filepath.Join(dir, "ctl")
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	master := exec.CommandContext(ctx, sshPath, "-F", "/dev/null", "-N", "-M", "-S", socket, "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "UserKnownHostsFile="+known, "-p", fmt.Sprint(addr.Port), "--", addr.IP.String())
	if err := master.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = master.Process.Kill(); _ = master.Wait() }()
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal("control socket did not open")
		case <-time.After(10 * time.Millisecond):
		}
	}
	files, err := hostfiles.OpenMux(ctx, sshPath, addr.IP.String(), socket)
	if err != nil {
		t.Fatal(err)
	}
	defer files.Close()
	if _, _, err := files.List(ctx, "/"); err != nil {
		t.Fatal(err)
	}
}
