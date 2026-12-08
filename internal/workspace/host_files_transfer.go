package workspace

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"

	"github.com/egoist/mygo"
)

// The native picker runs off the UI frame. Capture the exact directory at the
// click, and check cancellation again before opening either file.
func (w *workspace) pickHostUpload() {
	f := w.hostFiles
	if f == nil || !f.ready || f.editor != nil {
		return
	}
	win, ctx, client, dir := w.win, f.ctx, f.client, f.dir
	w.hostFileTask(f, "上传文件", func() (func(), error) {
		files, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "选择上传到 " + dir + " 的文件"})
		if err != nil || len(files) == 0 || ctx.Err() != nil {
			return nil, err
		}
		local := files[0]
		name := filepath.Base(local)
		err = client.Upload(ctx, local, path.Join(dir, name), w.fileProgress(ctx, f))
		return func() { w.loadHostDir(dir, fmt.Sprintf("已上传 %s", name)) }, err
	})
}

func (w *workspace) pickHostDownload(entry fs.FileInfo) {
	f := w.hostFiles
	if f == nil || !f.ready || f.editor != nil || !entry.Mode().IsRegular() {
		return
	}
	win, ctx, client, name := w.win, f.ctx, f.client, entry.Name()
	remote := path.Join(f.dir, name)
	w.hostFileTask(f, "下载文件", func() (func(), error) {
		// Never allow a remote entry to suggest a path outside the save folder.
		suggestion := name
		if !filepath.IsLocal(name) || filepath.Base(name) != name {
			suggestion = "download"
		}
		local, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: "下载 " + name, DefaultPath: suggestion, CreateDirectories: true})
		if err != nil || local == "" || ctx.Err() != nil {
			return nil, err
		}
		err = client.Download(ctx, remote, local, w.fileProgress(ctx, f))
		return func() { f.status = "已下载到 " + local }, err
	})
}

// The transfer loop coalesces byte updates before calling back.
func (w *workspace) fileProgress(ctx context.Context, f *hostFileBrowser) func(int64, int64) {
	return func(done, total int64) {
		if ctx.Err() != nil {
			return
		}
		mygo.RunOnMain(func() {
			if w.hostFiles == f && ctx.Err() == nil {
				f.done, f.total = done, total
				w.refresh()
			}
		})
	}
}

func (w *workspace) askRemoveHostFile(entry fs.FileInfo) {
	f := w.hostFiles
	if f == nil || !f.ready || f.busy != "" || f.editor != nil {
		return
	}
	f.remove = path.Join(f.dir, entry.Name())
	w.refresh()
}

func (w *workspace) confirmRemoveHostFile() {
	f := w.hostFiles
	if f == nil || !f.ready || f.busy != "" || f.remove == "" {
		return
	}
	ctx, client, dir, target := f.ctx, f.client, f.dir, f.remove
	f.remove = ""
	w.hostFileTask(f, "删除文件", func() (func(), error) {
		err := client.Delete(ctx, target)
		return func() { w.loadHostDir(dir, "已删除 "+path.Base(target)) }, err
	})
}
