package hostfiles

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

// Exercise the actual SFTP wire protocol against a server working exclusively
// with test-created paths. No SSH daemon, network access, or real profile.
func TestSFTPWorkflow(t *testing.T) {
	root := t.TempDir()
	local := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	a, b := net.Pipe()
	srv, err := sftp.NewServer(b, sftp.WithServerWorkingDirectory(root), sftp.WithDebug(io.Discard))
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = srv.Serve(); _ = srv.Close() }()
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	c, err := OpenPipe(ctx, a, a, a.Close)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	folder := filepath.Join(root, "docs")
	if err = os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	name := "sample '文件;$.txt"
	p := filepath.Join(root, name)
	src := filepath.Join(local, "source")
	data := bytes.Repeat([]byte("一行\r\n"), 60000)
	if err = os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	var ticks []int64
	if err = c.Upload(ctx, src, p, func(done, total int64) {
		if total != int64(len(data)) {
			t.Fatalf("unexpected total %d", total)
		}
		ticks = append(ticks, done)
	}); err != nil {
		t.Fatal(err)
	}
	if len(ticks) < 3 || ticks[0] != 0 || ticks[len(ticks)-1] != int64(len(data)) || ticks[1] <= 0 || ticks[1] >= int64(len(data)) {
		t.Fatalf("no incremental progress: %v", ticks)
	}
	if err = c.Upload(ctx, src, p, nil); err == nil {
		t.Fatal("overwrote existing upload")
	}
	dir, entries, err := c.List(ctx, ".")
	if err != nil || dir != root || len(entries) != 2 || !entries[0].IsDir() || entries[1].Name() != name {
		t.Fatalf("list %q %v: %v", dir, entries, err)
	}
	text, err := c.ReadText(ctx, p)
	if err != nil || text != string(data) {
		t.Fatalf("read: %v", err)
	}
	if err = os.Chmod(p, 0640); err != nil {
		t.Fatal(err)
	}
	if err = c.SaveText(ctx, p, text, "edited\r\n"); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(p)
	if err != nil || st.Mode().Perm() != 0640 {
		t.Fatalf("mode not preserved: %v %v", st, err)
	}
	if err = c.SaveText(ctx, p, text, "stale"); err == nil {
		t.Fatal("stale edit accepted")
	}
	out := filepath.Join(local, "download")
	if err = c.Download(ctx, p, out, nil); err != nil {
		t.Fatal(err)
	}
	read, err := os.ReadFile(out)
	if err != nil || string(read) != "edited\r\n" {
		t.Fatalf("download mismatch: %q %v", read, err)
	}
	// Download failure cannot truncate an existing local file.
	op, stop := context.WithCancel(ctx)
	err = c.Download(op, p, out, func(_, _ int64) { stop() })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled download: %v", err)
	}
	read, err = os.ReadFile(out)
	if err != nil || string(read) != "edited\r\n" {
		t.Fatal("canceled download changed existing file")
	}
	abandoned := filepath.Join(root, "canceled")
	op, stop = context.WithCancel(ctx)
	err = c.Upload(op, src, abandoned, func(done, _ int64) {
		if done > 0 {
			stop()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled upload: %v", err)
	}
	_, err = os.Lstat(abandoned)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial upload published: %v", err)
	}
	tmp, _ := filepath.Glob(filepath.Join(root, ".cyros-*.part"))
	if len(tmp) != 0 {
		t.Fatalf("left temporary files: %v", tmp)
	}
	conflict := filepath.Join(root, "conflict")
	err = c.Upload(ctx, src, conflict, func(done, _ int64) {
		if done == 0 {
			if e := os.WriteFile(conflict, []byte("other"), 0600); e != nil {
				t.Fatal(e)
			}
		}
	})
	if err == nil {
		t.Fatal("accepted racing upload")
	}
	v, e := os.ReadFile(conflict)
	if e != nil || string(v) != "other" {
		t.Fatal("overwrote racing upload")
	}
	link := filepath.Join(folder, "link")
	if err = os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	if _, err = c.ReadText(ctx, link); err == nil {
		t.Fatal("followed symlink")
	}
	if err = c.Delete(ctx, folder); err == nil {
		t.Fatal("removed non-empty directory")
	}
	if err = c.Delete(ctx, link); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(p); err != nil {
		t.Fatal("deleting link removed target")
	}
	if err = c.Delete(ctx, folder); err != nil {
		t.Fatal(err)
	}
	if err = c.Delete(ctx, p); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(p, []byte{0, 'x'}, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = c.ReadText(ctx, p); err == nil {
		t.Fatal("accepted binary")
	}
	if err = os.Truncate(p, MaxTextSize+1); err != nil {
		t.Fatal(err)
	}
	if _, err = c.ReadText(ctx, p); err == nil {
		t.Fatal("accepted oversized file")
	}
	if err = c.Delete(ctx, "/"); err == nil {
		t.Fatal("accepted root removal")
	}
	cancel()
	if _, _, err = c.List(context.Background(), root); err == nil {
		t.Fatal("client survived panel close")
	}
}
