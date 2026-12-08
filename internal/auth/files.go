package auth

import (
	"context"
	"io"

	"cyros.com/shell/internal/hostfiles"
	"golang.org/x/crypto/ssh"
)

// OpenFiles opens a sibling subsystem channel, without re-authenticating or
// consuming terminal bytes. A stalled channel open holds the per-connection
// gate until the server answers or the terminal disconnects.
func (c *Conn) OpenFiles(ctx context.Context) (*hostfiles.Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.client == nil || !c.fileOpening.CompareAndSwap(false, true) {
		return nil, hostfiles.ErrUnavailable
	}
	type result struct {
		client *hostfiles.Client
		err    error
	}
	done := make(chan result, 1)
	go func() {
		client, err := c.openFiles(ctx)
		c.fileOpening.Store(false)
		done <- result{client, err}
	}()
	select {
	case r := <-done:
		return r.client, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *Conn) openFiles(ctx context.Context) (*hostfiles.Client, error) {
	ch, requests, err := c.client.OpenChannel("session", nil)
	if err != nil {
		return nil, hostfiles.ErrUnavailable
	}
	go ssh.DiscardRequests(requests)
	stop := context.AfterFunc(ctx, func() { _ = ch.Close() })
	defer stop()
	if ctx.Err() != nil {
		_ = ch.Close()
		return nil, ctx.Err()
	}
	ok, err := ch.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{"sftp"}))
	if err != nil || !ok {
		_ = ch.Close()
		return nil, hostfiles.ErrUnavailable
	}
	// Closing an SSH channel need not wake readers until the peer acknowledges.
	// Local pipes let the file panel close immediately without killing the shell.
	stdout, send := io.Pipe()
	recv, stdin := io.Pipe()
	go func() {
		_, err := io.Copy(send, ch)
		_ = send.CloseWithError(err)
	}()
	go func() {
		_, err := io.Copy(ch, recv)
		_ = recv.CloseWithError(err)
		_ = ch.CloseWrite()
	}()
	go func() { _, _ = io.Copy(io.Discard, ch.Stderr()) }()
	return hostfiles.OpenPipe(ctx, stdout, stdin, func() error {
		_ = stdout.Close()
		_ = stdin.Close()
		_ = recv.Close()
		go ch.Close()
		return nil
	})
}
