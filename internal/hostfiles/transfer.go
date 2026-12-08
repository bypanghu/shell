package hostfiles

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"

	"github.com/pkg/sftp"
)

// Bytes are counted after each destination write, not when merely queued.
// Coalesce progress to keep large transfers from flooding the native UI.
func transfer(ctx context.Context, dst io.Writer, src io.Reader, size int64, progress func(int64, int64)) error {
	if size < 0 {
		return errors.New("文件大小无效")
	}
	if progress != nil {
		progress(0, size)
	}
	var done int64
	var last time.Time
	buf := make([]byte, 128<<10)
	for done < size {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := io.ReadFull(src, buf[:min(int64(len(buf)), size-done)])
		if err != nil {
			return err
		}
		written, err := dst.Write(buf[:n])
		if err != nil {
			return err
		}
		if written != n {
			return io.ErrShortWrite
		}
		done += int64(written)
		if progress != nil && (done == size || time.Since(last) >= 80*time.Millisecond) {
			progress(done, size)
			last = time.Now()
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var extra [1]byte
	n, err := src.Read(extra[:])
	if err != io.EOF || n != 0 {
		if err != nil {
			return err
		}
		return errors.New("文件在传输过程中发生变化，请重试")
	}
	return nil
}

// Stage remote writes next to the target and publish only complete files. A
// random exclusive creation and private permissions precede all data writes.
func (c *Client) stage(ctx context.Context, remote string, mode fs.FileMode, write func(*sftp.File) error, commit func(string) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validTarget(remote); err != nil {
		return err
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return err
	}
	tmp := path.Join(path.Dir(remote), ".cyros-"+hex.EncodeToString(id[:])+".part")
	f, err := c.files.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return err
	}
	defer c.files.Remove(tmp)
	err = f.Chmod(0600)
	if err == nil {
		err = write(f)
	}
	if err == nil && mode.Perm() != 0600 {
		err = f.Chmod(mode.Perm())
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return commit(tmp)
}

// Upload refuses to overwrite even when another user creates the destination
// during transfer (SFTP v3 ordinary rename has no-replace semantics).
func (c *Client) Upload(ctx context.Context, local, remote string, progress func(int64, int64)) error {
	if err := validTarget(remote); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := c.files.Lstat(remote); err == nil {
		return errors.New("远端已有同名文件，不会覆盖")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	f, err := os.Open(local)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return errors.New("请选择普通文件上传")
	}
	return c.stage(ctx, remote, 0600, func(w *sftp.File) error {
		return transfer(ctx, w, f, st.Size(), progress)
	}, func(tmp string) error {
		if _, ok := c.files.HasExtension("hardlink@openssh.com"); ok {
			return c.files.Link(tmp, remote)
		}
		// Ordinary SFTP v3 rename must fail if the destination exists. Also
		// check immediately before rename for non-conforming servers.
		if _, err := c.files.Lstat(remote); err == nil {
			return errors.New("远端已有同名文件，不会覆盖")
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return c.files.Rename(tmp, remote)
	})
}

// Download replaces a user-confirmed local destination only after success.
func (c *Client) Download(ctx context.Context, remote, local string, progress func(int64, int64)) error {
	f, st, err := c.openRegular(ctx, remote)
	if err != nil {
		return err
	}
	defer f.Close()
	old, err := os.Lstat(local)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if old != nil && !old.Mode().IsRegular() {
		return errors.New("本地目标不是普通文件")
	}
	out, err := os.CreateTemp(filepath.Dir(local), ".cyros-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	err = transfer(ctx, out, f, st.Size(), progress)
	closeErr := out.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if old == nil { // Do not replace a destination created after the user selected the name.
		return os.Link(out.Name(), local)
	}
	now, err := os.Lstat(local)
	if err != nil {
		return err
	}
	if !os.SameFile(old, now) || old.Size() != now.Size() || old.ModTime() != now.ModTime() {
		return fmt.Errorf("本地目标已被更改，未覆盖 %s", filepath.Base(local))
	}
	return os.Rename(out.Name(), local)
}
