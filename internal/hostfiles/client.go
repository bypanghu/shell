// Package hostfiles manages files over an SFTP channel of an existing SSH session.
package hostfiles

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

var ErrUnavailable = errors.New("无法打开 SFTP，请确认 SSH 会话已连接且服务器支持 SFTP")

// Client owns only the subsystem channel, never the authenticated terminal.
type Client struct {
	files        *sftp.Client
	closeChannel func() error
	stop         func() bool
}

// OpenPipe negotiates SFTP. closeChannel must interrupt reads and writes and
// release the channel without closing the terminal or waiting on the peer.
func OpenPipe(ctx context.Context, r io.Reader, w io.WriteCloser, closeChannel func() error) (*Client, error) {
	closeOnce := sync.OnceValue(closeChannel)
	stop := context.AfterFunc(ctx, func() { _ = closeOnce() })
	files, err := sftp.NewClientPipe(r, w)
	if err != nil || ctx.Err() != nil {
		stop()
		_ = closeOnce()
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, ErrUnavailable
	}
	return &Client{files: files, closeChannel: closeOnce, stop: stop}, nil
}
func (c *Client) Close() error { c.stop(); return c.closeChannel() }

// filenames that cannot round trip safely via a native text control are not
// actionable. In particular, never map a hostile entry back to a parent dir.
func validName(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.Contains(s, "/") && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}
func validTarget(s string) error {
	if !path.IsAbs(s) || path.Clean(s) != s || s == "/" || !validName(path.Base(s)) || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return errors.New("文件路径无效")
	}
	return nil
}

func (c *Client) List(ctx context.Context, dir string) (string, []fs.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return "", nil, err
	}
	if dir == "" {
		dir = "."
	}
	canonical, err := c.files.RealPath(dir)
	if err != nil {
		return "", nil, err
	}
	if !path.IsAbs(canonical) || strings.IndexFunc(canonical, unicode.IsControl) >= 0 || !utf8.ValidString(canonical) {
		return "", nil, errors.New("服务器返回的目录路径无效")
	}
	canonical = path.Clean(canonical)
	entries, err := c.files.ReadDirContext(ctx, canonical)
	if err != nil {
		return "", nil, err
	}
	visible := entries[:0]
	for _, e := range entries {
		if validName(e.Name()) {
			visible = append(visible, e)
		}
	}
	sort.Slice(visible, func(i, j int) bool {
		a, b := visible[i], visible[j]
		if a.IsDir() != b.IsDir() {
			return a.IsDir()
		}
		return a.Name() < b.Name()
	})
	return canonical, visible, nil
}

// Delete never recurses; deleting a symbolic link removes the link itself.
func (c *Client) Delete(ctx context.Context, remote string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validTarget(remote); err != nil {
		return err
	}
	st, err := c.files.Lstat(remote)
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if st.IsDir() {
		return c.files.RemoveDirectory(remote)
	}
	return c.files.Remove(remote)
}

func (c *Client) openRegular(ctx context.Context, remote string) (*sftp.File, fs.FileInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if err := validTarget(remote); err != nil {
		return nil, nil, err
	}
	st, err := c.files.Lstat(remote)
	if err != nil {
		return nil, nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, nil, errors.New("只能打开普通文件，不会跟随符号链接")
	}
	f, err := c.files.Open(remote)
	if err != nil {
		return nil, nil, err
	}
	st, err = f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		if err == nil {
			err = errors.New("文件类型已更改")
		}
		return nil, nil, err
	}
	return f, st, nil
}
