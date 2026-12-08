package workspace

import (
	"path"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// hostFileEditorUI is the code editor of the open remote file. MyGo keeps
// it on the page element, and it is rebuilt for each hostFileEditor the
// controller opens. The buffer owns the edits (undo, carets, each line's
// ending); its text is copied into the controller's text field as it
// changes, so save, the discard check and the navigation guards read the
// live content without knowing about the editor.
type hostFileEditorUI struct {
	owner   *hostFileEditor
	state   editor.State
	handle  ui.Handle
	dark    bool
	version uint64
}

// hostFileEditorPage shows one text file in a code editor, with a save bar
// that doubles as the status line.
func (w *workspace) hostFileEditorPage(c *ui.Context, f *hostFileBrowser, v *hostFilesView) {
	d, t := f.editor, c.Theme()
	s := &v.editor
	s.prepare(d, c)
	ui.Row(c).Padding(20, 24, 16).Gap(12).AlignItems(ui.Center).Children(func() {
		back := ui.Button(c, "返回文件列表").Disabled(f.busy != "")
		back.OnClick(func() {
			v.discardZoom = zoomFromTrigger(back)
			w.leaveHostEditor()
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, path.Base(d.path)).FontSize(t.Rem(1.5)).FontWeight(600).Role(ui.RoleHeading).SingleLine().Ellipsis("…")
			ui.Text(c, d.path).Font("Menlo").SingleLine().TruncateMiddle().TextColor(t.TextMuted)
		})
	})
	busy := f.busy != ""
	ui.Column(c).Padding(0, 24, 12).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Grow(1).FillWidth().MinHeight(0).Radius(panelCornerRadius).Background(panelSurface(c)).Border(1, t.Border).Clip().
			Children(func() { editor.View(c, &s.state).Bind(&s.handle).AutoFocus().Grow(1).FillWidth() })
	})
	s.flush(d) // the frame's edits, before the bar reads them
	if d.text == d.original {
		s.state.Buffer.MarkSaved() // the gutter shows changes against the saved file
	}
	dirty := d.text != d.original
	ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Gap(12).Padding(12, 24).
		Background(panelSurface(c)).BorderWidth(1, 0, 0, 0).BorderColor(t.Border).Children(func() {
		switch {
		case f.problem != "":
			ui.Text(c, f.problem).Role(ui.RoleAlert).TextColor(t.Danger).Grow(1).MinWidth(0)
		case busy:
			ui.Row(c).Gap(8).AlignItems(ui.Center).Grow(1).MinWidth(0).Children(func() {
				ui.Spinner(c).Label(f.busy)
				ui.Text(c, f.busy).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
			})
		case dirty:
			ui.Text(c, "已修改").TextColor(t.Warning)
		default:
			ui.Text(c, "已保存").TextColor(t.TextMuted)
		}
		save := ui.PrimaryButton(c, "保存").KeyShortcuts(ui.Cmd, ui.KeyS).Disabled(busy || !dirty)
		save.OnClick(func() {
			s.flush(d)
			w.saveHostFile()
		})
	})
	// Escape leaves the editor only when the editor itself has no use for
	// it (several carets, the find bar); Cmd+S saves from anywhere.
	if !f.discard && !s.handle.FocusWithin(c) && c.Shortcut(0, ui.KeyEscape) {
		w.leaveHostEditor()
	}
	if !f.discard && !busy && dirty && c.Shortcut(ui.Cmd, ui.KeyS) {
		w.saveHostFile()
	}
}

// prepare gives the editor d's text when d is new to it, and keeps its
// theme following the window's appearance.
func (s *hostFileEditorUI) prepare(d *hostFileEditor, c *ui.Context) {
	if s.owner != d {
		buf := editor.NewBuffer(d.text)
		buf.SetLanguage(editor.LanguageFor(path.Base(d.path)))
		s.state = editor.State{Buffer: buf, Label: "文件内容", Indent: editor.IndentDetect,
			Bindings: []editor.Binding{{Mods: ui.Cmd, Key: ui.KeyS, Command: editor.NoCommand}}}
		s.owner, s.version, s.dark = d, buf.Version(), false
	}
	if s.dark != c.Theme().Dark {
		s.dark = c.Theme().Dark
		th := editor.DefaultTheme(c.Theme())
		th.Background = panelSurface(c)
		s.state.Theme = th
	}
}

// flush copies the buffer into the controller's text when it changed,
// writing each line with the ending the file gave it (WriteTo), so a
// CRLF file saves as CRLF.
func (s *hostFileEditorUI) flush(d *hostFileEditor) {
	buf := s.state.Buffer
	if buf == nil || buf.Version() == s.version {
		return
	}
	s.version = buf.Version()
	var b strings.Builder
	if _, err := buf.WriteTo(&b); err != nil {
		d.text = buf.String()
		return
	}
	d.text = b.String()
}
