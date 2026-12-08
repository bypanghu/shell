package workspace

import (
	"context"
	"fmt"
	"io/fs"
	"path"

	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/hostfiles"
	"github.com/egoist/mygo"
)

const hostFilesPage = "host-files"

type hostFileOpener func(context.Context) (*hostfiles.Client, error)

type hostFileEditor struct{ path, original, text string }

type hostFileBrowser struct {
	owner                 *session
	ctx                   context.Context
	cancel                context.CancelFunc
	client                *hostfiles.Client
	dir                   string
	entries               []fs.FileInfo
	ready                 bool
	busy, status, problem string
	done, total           int64
	editor                *hostFileEditor
	remove                string
	discard               bool
	afterDiscard          func()
}

// Prefer the active tab when multiple terminals share a saved profile.
func (w *workspace) fileSessionFor(p config.Profile) *session {
	source := sshSource(p, false)
	matches := func(s *session) bool {
		return s != nil && s.source == source && s.name == p.Label && s.openFiles != nil && !s.exited()
	}
	if matches(w.active) {
		return w.active
	}
	for _, s := range w.sessions {
		if matches(s) {
			return s
		}
	}
	return nil
}

func (w *workspace) openHostFiles(s *session) {
	if w.closed || s == nil || s.openFiles == nil || s.exited() || w.hostFiles != nil {
		return
	}
	w.selectSession(s)
	w.hostFiles = &hostFileBrowser{owner: s, total: -1}
	w.show(hostFilesPage)
	w.retryHostFiles()
}

func (w *workspace) stopHostFiles() {
	if f := w.hostFiles; f != nil {
		w.hostFiles = nil
		if f.cancel != nil {
			f.cancel() // also releases the SFTP channel, not the terminal
		}
	}
}

func (w *workspace) retryHostFiles() {
	f := w.hostFiles
	if f == nil || f.busy != "" || f.editor != nil {
		return
	}
	if f.cancel != nil {
		f.cancel()
	}
	f.ctx, f.cancel = context.WithCancel(context.Background())
	f.client, f.ready = nil, false
	ctx, open := f.ctx, f.owner.openFiles
	dir := f.dir
	if dir == "" {
		dir = "."
	}
	w.hostFileTask(f, "连接文件服务", func() (func(), error) {
		client, err := open(ctx)
		if err != nil {
			return nil, fmt.Errorf("请确认终端已登录且主机已启用 SFTP：%w", err)
		}
		return func() { f.client = client; w.listHostFiles(dir) }, nil
	})
}

// Only one operation owns the browser at a time. Results from a closed browser
// (including a native picker returning late) never reach its replacement.
func (w *workspace) hostFileTask(f *hostFileBrowser, label string, work func() (func(), error)) {
	if w.hostFiles != f || f.busy != "" {
		return
	}
	f.busy, f.status, f.problem = label, "", ""
	f.done, f.total = 0, -1
	ctx := f.ctx
	w.refresh()
	go func() {
		if ctx.Err() != nil {
			return
		}
		apply, err := work()
		if ctx.Err() != nil {
			return
		}
		mygo.RunOnMain(func() {
			if ctx.Err() != nil || w.hostFiles != f {
				return
			}
			f.busy, f.total = "", -1
			if err != nil {
				f.problem = label + "失败：" + err.Error()
			} else if apply != nil {
				apply()
			}
			w.refresh()
		})
	}()
}

func (w *workspace) listHostFiles(dir string) { w.loadHostDir(dir, "") }

func (w *workspace) loadHostDir(dir, message string) {
	f := w.hostFiles
	if f == nil || f.client == nil || f.editor != nil {
		return
	}
	ctx, client := f.ctx, f.client
	w.hostFileTask(f, "读取目录", func() (func(), error) {
		canonical, entries, err := client.List(ctx, dir)
		return func() { f.dir, f.entries, f.ready, f.status = canonical, entries, true, message }, err
	})
}

func (w *workspace) viewHostFile(entry fs.FileInfo) {
	f := w.hostFiles
	if f == nil || !f.ready || f.busy != "" || f.editor != nil {
		return
	}
	name := path.Join(f.dir, entry.Name())
	if entry.IsDir() {
		w.listHostFiles(name)
		return
	}
	if !entry.Mode().IsRegular() {
		return
	}
	ctx, client := f.ctx, f.client
	w.hostFileTask(f, "打开文本", func() (func(), error) {
		text, err := client.ReadText(ctx, name)
		return func() { f.editor = &hostFileEditor{path: name, original: text, text: text} }, err
	})
}

func (w *workspace) saveHostFile() {
	f := w.hostFiles
	if f == nil || f.editor == nil || f.editor.text == f.editor.original {
		return
	}
	e := f.editor
	ctx, client, original, edited := f.ctx, f.client, e.original, e.text
	w.hostFileTask(f, "保存文本", func() (func(), error) {
		err := client.SaveText(ctx, e.path, original, edited)
		return func() { e.original = edited; f.status = "已保存" }, err
	})
}

func (w *workspace) leaveHostFiles() { w.show("") }

func (w *workspace) leaveHostEditor() {
	f := w.hostFiles
	if f == nil || f.busy != "" || f.editor == nil || w.confirmHostFileNavigation(w.leaveHostEditor) {
		return
	}
	f.editor = nil
	w.listHostFiles(f.dir)
}

func (w *workspace) confirmHostFileNavigation(next func()) bool {
	f := w.hostFiles
	if f == nil || f.editor == nil || f.editor.original == f.editor.text {
		return false
	}
	f.discard, f.afterDiscard = true, next
	w.refresh()
	return true
}

func (w *workspace) discardHostEdits() {
	f := w.hostFiles
	if f == nil || !f.discard || f.editor == nil {
		return
	}
	f.editor.text = f.editor.original
	next := f.afterDiscard
	f.discard, f.afterDiscard = false, nil
	if next != nil {
		next()
	}
}
