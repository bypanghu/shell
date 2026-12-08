package workspace

import (
	"context"
	"io/fs"
	"testing"
	"testing/fstest"

	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/hostfiles"
	"github.com/egoist/mygo/ui"
)

func TestHostFileBrowserLifecycle(t *testing.T) {
	p := config.Profile{Label: "Work", Host: "host.test", Port: 22, User: "dev"}
	s := &session{name: p.Label, source: sshSource(p, false), openFiles: func(context.Context) (*hostfiles.Client, error) { panic("unexpected connection") }}
	w := &workspace{settings: config.Defaults(), active: s, sessions: []*session{s}, page: hostFilesPage}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	st, err := fs.Stat(fstest.MapFS{"notes.txt": {Data: []byte("one")}}, "notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	f := &hostFileBrowser{owner: s, ctx: ctx, cancel: cancel, ready: true, dir: "/work", entries: []fs.FileInfo{st}, total: -1}
	w.hostFiles = f
	if w.fileSessionFor(p) != s {
		t.Fatal("live profile missing")
	}
	p.User = "other"
	if w.fileSessionFor(p) != nil {
		t.Fatal("matched a different login")
	}
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().AlignItems(ui.Stretch).Children(func() {
			if w.hostFiles != nil {
				w.hostFilesView(c)
			}
		})
	}, 720, 440)
	if !app.HasText("notes.txt") {
		t.Fatalf("file not visible: %v", app.Texts())
	}
	if err := app.Click("删除 notes.txt"); err != nil {
		t.Fatal(err)
	}
	app.Frame()
	if f.remove != "/work/notes.txt" || f.busy != "" {
		t.Fatal("deletion must wait for confirmation")
	}
	app.Key(0, ui.KeyEscape)
	if f.remove != "" || len(f.entries) != 1 {
		t.Fatal("canceling deletion should keep the file")
	}
	f.busy, f.done, f.total = "上传文件", 512, 1024
	app.Frame()
	if !app.HasText("上传文件 512 B / 1.0 KB（50%）") {
		t.Fatalf("missing byte progress: %v", app.Texts())
	}
	f.busy, f.total = "", -1
	f.editor = &hostFileEditor{path: "/work/notes.txt", original: "one\r\n", text: "one\r\n"}
	app.Frame()
	if err := app.Click("文件内容"); err != nil {
		t.Fatal(err)
	}
	app.Key(ui.Cmd, ui.KeyHome)
	app.Type("two")
	app.Frame()
	if f.editor.text != "twoone\r\n" {
		t.Fatalf("edit not propagated or original line endings lost: %q", f.editor.text)
	}
	w.show("profiles")
	app.Frame()
	if !f.discard || f.editor.text != "twoone\r\n" || w.page != hostFilesPage || ctx.Err() != nil {
		t.Fatal("navigating away lost edited file")
	}
	w.discardHostEdits()
	if w.page != "profiles" || ctx.Err() == nil || w.hostFiles != nil || w.active != s {
		t.Fatal("confirmed navigation must release file channel, not terminal")
	}
}
