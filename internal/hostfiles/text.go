package hostfiles

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"unicode"
	"unicode/utf8"

	"github.com/pkg/sftp"
)

const MaxTextSize = 1 << 20

func validateText(text string) error {
	if len(text) > MaxTextSize {
		return errors.New("超过 1 MiB，无法在编辑器中打开；请下载文件")
	}
	if !utf8.ValidString(text) {
		return errors.New("仅支持 UTF-8 文本；请下载此文件")
	}
	for _, r := range text {
		if unicode.IsControl(r) && r != '\r' && r != '\n' && r != '\t' {
			return errors.New("文件包含二进制控制字符；请下载此文件")
		}
	}
	return nil
}

func (c *Client) readText(ctx context.Context, remote string) (string, fs.FileInfo, error) {
	f, st, err := c.openRegular(ctx, remote)
	if err != nil {
		return "", nil, err
	}
	defer f.Close()
	if st.Size() > MaxTextSize {
		return "", nil, errors.New("超过 1 MiB，无法在编辑器中打开；请下载文件")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxTextSize+1))
	if err != nil {
		return "", nil, err
	}
	if err = ctx.Err(); err != nil {
		return "", nil, err
	}
	text := string(data)
	if err = validateText(text); err != nil {
		return "", nil, err
	}
	return text, st, nil
}
func (c *Client) ReadText(ctx context.Context, remote string) (string, error) {
	text, _, err := c.readText(ctx, remote)
	return text, err
}

// SaveText never falls back to truncate-in-place. Refuse a stale editor or a
// server without atomic replace support rather than risk destroying the file.
func (c *Client) SaveText(ctx context.Context, remote, original, edited string) error {
	if err := validateText(edited); err != nil {
		return err
	}
	if _, ok := c.files.HasExtension("posix-rename@openssh.com"); !ok {
		return errors.New("服务器不支持原子替换，未修改原文件")
	}
	current, st, err := c.readText(ctx, remote)
	if err != nil {
		return err
	}
	conflict := errors.New("文件已在远端更改，未保存；请重新打开")
	if current != original {
		return conflict
	}
	if current == edited {
		return nil
	}
	if st.Mode()&(fs.ModeSetuid|fs.ModeSetgid|fs.ModeSticky) != 0 {
		return errors.New("不支持替换带特殊权限的文件")
	}
	return c.stage(ctx, remote, st.Mode(), func(f *sftp.File) error {
		// Atomic replacement creates a new inode. Never silently change ownership.
		staged, err := f.Stat()
		if err != nil {
			return err
		}
		a, aok := st.Sys().(*sftp.FileStat)
		b, bok := staged.Sys().(*sftp.FileStat)
		if aok && bok && (a.UID != b.UID || a.GID != b.GID) {
			if err = f.Chown(int(a.UID), int(a.GID)); err != nil {
				return errors.New("无法保留原文件所有者，未保存")
			}
		}
		_, err = io.WriteString(f, edited)
		return err
	}, func(tmp string) error {
		current, latest, err := c.readText(ctx, remote)
		if err != nil {
			return err
		}
		if current != original || latest.Mode() != st.Mode() || latest.ModTime() != st.ModTime() {
			return conflict
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		return c.files.PosixRename(tmp, remote)
	})
}
