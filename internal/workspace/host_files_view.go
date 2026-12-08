package workspace

import (
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
)

// hostFilesView draws the remote file browser of the SSH session that
// opened it. The controller (hostFileBrowser) owns every decision; the view
// renders its state and forwards actions, keeping the little MyGo needs
// across frames on the page element itself.
func (w *workspace) hostFilesView(c *ui.Context) {
	f := w.hostFiles
	if f == nil {
		return
	}
	page := ui.Column(c.Key("host files")).Grow(1).FillWidth().AlignItems(ui.Stretch)
	v := ui.Local(page, "view", func() hostFilesView { return hostFilesView{chosen: -1} })
	if v == nil {
		return
	}
	page.Children(func() {
		if f.editor != nil {
			w.hostFileEditorPage(c, f, v)
		} else {
			w.hostFileBrowserPage(c, f, v)
		}
		w.hostFileRemoveDialog(c, f, v)
		w.hostFileDiscardDialog(c, f, v)
	})
}

// hostFilesView is widget state that outlives a frame: the table's place
// and choice, the code editor and the confirmations' zoom origins.
type hostFilesView struct {
	dir         string
	list        ui.ListState
	chosen      int
	editor      hostFileEditorUI
	removeZoom  dialogZoom
	discardZoom dialogZoom
}

func (w *workspace) hostFileBrowserPage(c *ui.Context, f *hostFileBrowser, v *hostFilesView) {
	t := c.Theme()
	busy := f.busy != ""
	ui.Row(c).Padding(20, 24, 16).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Button(c, "返回终端").OnClick(w.leaveHostFiles)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			title, address := "文件", ""
			if owner := f.owner; owner != nil {
				title, address = owner.name, owner.address()
			}
			ui.Text(c, title).FontSize(t.Rem(1.5)).FontWeight(600).Role(ui.RoleHeading).SingleLine().Ellipsis("…")
			if address != "" {
				ui.Text(c, address).Font("Menlo").SingleLine().TextColor(t.TextMuted)
			}
		})
		ui.Button(c, "上传…").Disabled(busy || !f.ready).OnClick(w.pickHostUpload)
		ui.Button(c, "刷新").Label("刷新目录").Tooltip(f.dir).Disabled(busy || !f.ready).OnClick(func() { w.listHostFiles(f.dir) })
	})
	ui.Column(c).Padding(0, 24, 24).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Grow(1).FillWidth().Radius(panelCornerRadius).Background(panelSurface(c)).Border(1, t.Border).Clip().Children(func() {
			if !f.ready {
				w.hostFilesCenter(c, f)
				return
			}
			w.hostFileToolbar(c, f, busy)
			if len(f.entries) == 0 {
				ui.Divider(c)
				hostFilesEmpty(c)
			} else {
				w.hostFileTable(c, f, v, busy)
			}
			ui.Divider(c)
			w.hostFileStatus(c, f)
		})
	})
}

// hostFilesCenter fills the list area while there is nothing to list:
// connecting, loading, or a failure that retry repairs.
func (w *workspace) hostFilesCenter(c *ui.Context, f *hostFileBrowser) {
	t := c.Theme()
	note := f.busy
	if note == "" {
		note = "正在读取…"
	}
	ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Padding(40, 24).Gap(10).Children(func() {
		if f.problem != "" {
			ui.Text(c, "无法打开文件列表").FontSize(16).FontWeight(600).Role(ui.RoleAlert)
			ui.Text(c, f.problem).TextColor(t.Danger).TextAlign(ui.Center)
			ui.Button(c, "重试").OnClick(w.retryHostFiles)
			return
		}
		ui.Spinner(c).Size(28, 28).Label(note)
		ui.Text(c, note).TextColor(t.TextMuted)
	})
}

func hostFilesEmpty(c *ui.Context) {
	ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Padding(40, 16).Children(func() {
		ui.Text(c, "此目录为空").TextColor(c.Theme().TextMuted)
	})
}

// hostFileToolbar is the path bar: the parent directory, and every
// ancestor of the current directory as a breadcrumb.
func (w *workspace) hostFileToolbar(c *ui.Context, f *hostFileBrowser, busy bool) {
	parent := path.Dir(f.dir)
	ui.Row(c).Padding(8, 12).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Button(c, "上级").Label("上级目录").Tooltip(parent).Disabled(busy || parent == f.dir).OnClick(func() { w.listHostFiles(parent) })
		if dir := f.dir; dir != "" {
			ui.ScrollHorizontal(c).Grow(1).MinWidth(0).Height(30).Children(func() {
				ui.Row(c).Role(ui.RoleNavigation).Label("当前路径").Gap(2).AlignItems(ui.Center).Children(func() {
					hostFileCrumbs(c, path.Clean(dir), func(p string) { w.listHostFiles(p) }, busy)
				})
			})
		}
	})
}

// hostFileCrumbs builds "/ › var › log", every part but the last opening
// its directory. The separators are hidden from assistive technology.
func hostFileCrumbs(c *ui.Context, dir string, open func(string), busy bool) {
	crumb := func(label, tip string) {
		b := ui.ButtonBase(c).Label(label).Tooltip(tip).Padding(3, 7).Radius(appCornerRadius).Disabled(busy)
		applyControlFeedback(b, c.Theme(), false)
		b.Children(func() { ui.Text(c, label).FontSize(13).SingleLine() }).OnClick(func() { open(tip) })
	}
	parts := strings.Split(strings.Trim(dir, "/"), "/")
	if parts[0] == "" { // the root
		ui.Text(c, "/").Font("Menlo").SingleLine()
		return
	}
	crumb("/", "/")
	current := "/"
	for i, part := range parts {
		ui.Text(c, "›").TextColor(c.Theme().TextMuted).AccessHidden(true)
		current = path.Join(current, part)
		if i == len(parts)-1 {
			ui.Text(c, part).FontWeight(600).SingleLine()
			continue
		}
		crumb(part, current)
	}
}

func hostFileColumns() []ui.TableColumn {
	return []ui.TableColumn{
		{Title: "名称", ID: "name"},
		{Title: "大小", ID: "size", Width: 84, Align: ui.End},
		{Title: "权限", ID: "mode", Width: 104},
		{Title: "修改时间", ID: "mtime", Width: 124},
		{Title: "操作", ID: "actions", Width: 218, Fixed: true},
	}
}

func (w *workspace) hostFileTable(c *ui.Context, f *hostFileBrowser, v *hostFilesView, busy bool) {
	if v.dir != f.dir { // another directory: forget the place and the choice
		v.dir, v.list, v.chosen = f.dir, ui.ListState{}, -1
	}
	list := &v.list
	list.Key = func(i int) any { return f.entries[i].Name() }
	list.Label = func(i int) string { return f.entries[i].Name() }
	list.Selected = &v.chosen
	list.CellMenu = func(m *ui.Menu, row, _ int) { w.hostFileMenu(m, f, v, f.entries[row]) }
	cols := hostFileColumns()
	table := ui.Table(c, list, cols, len(f.entries), func(row, col int) {
		w.hostFileCell(c, f, v, cols[col].ID, row, col, busy)
	})
	table.Grow(1).MinHeight(0)
	if busy {
		return
	}
	if table.Submitted() && v.chosen >= 0 && v.chosen < len(f.entries) {
		w.viewHostFile(f.entries[v.chosen])
	}
	if list.Shortcut(c, 0, ui.KeyDelete) && v.chosen >= 0 && v.chosen < len(f.entries) {
		v.removeZoom = dialogZoom{}
		w.askRemoveHostFile(f.entries[v.chosen])
	}
}

func (w *workspace) hostFileCell(c *ui.Context, f *hostFileBrowser, v *hostFilesView, id string, row, col int, busy bool) {
	t := c.Theme()
	e := f.entries[row]
	// Text of a color of its own must follow the chosen cell, which the
	// accent fills only while the table has the focus and gray otherwise.
	chosen := v.list.CellSelected(row, col) && v.list.Emphasized(c)
	muted := t.TextMuted
	if chosen {
		muted = t.AccentText
	}
	switch id {
	case "name":
		link := e.Mode()&fs.ModeSymlink != 0
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			icon := muted // files
			switch {
			case e.IsDir():
				icon = t.Accent
			case link:
				icon = t.Warning
			}
			if chosen {
				icon = t.AccentText
			}
			ui.Icon(c, hostFileIcon(e)).Size(16, 16).Shrink(0).TextColor(icon)
			ui.Text(c, e.Name()).SingleLine().Ellipsis("…")
			if link {
				ui.Text(c, "链接").FontSize(12).TextColor(muted)
			} else if !e.IsDir() && !e.Mode().IsRegular() {
				ui.Text(c, "特殊文件").FontSize(12).TextColor(muted)
			}
		})
	case "size":
		text := "—"
		if !e.IsDir() {
			text = hostFileSize(e.Size())
		}
		ui.Text(c, text).TextColor(muted)
	case "mode":
		ui.Text(c, hostFileMode(e.Mode())).Font("Menlo").FontSize(12).SingleLine().TextColor(muted)
	case "mtime":
		ui.Text(c, hostFileModTime(e.ModTime())).SingleLine().TextColor(muted)
	case "actions":
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			if e.IsDir() {
				ui.Button(c, "打开").Label("打开 "+e.Name()).Disabled(busy).OnClick(func() { w.viewHostFile(e) })
			} else if e.Mode().IsRegular() {
				ui.Button(c, "编辑").Label("编辑 "+e.Name()).Disabled(busy).OnClick(func() { w.viewHostFile(e) })
				ui.Button(c, "下载").Label("下载 "+e.Name()).Disabled(busy).OnClick(func() { w.pickHostDownload(e) })
			}
			tip := "删除 " + e.Name()
			switch {
			case e.IsDir():
				tip = "删除空目录 " + e.Name()
			case e.Mode()&fs.ModeSymlink != 0:
				tip = "只删除链接本身，不影响它指向的文件"
			}
			remove := ui.Button(c, "删除").Label("删除 " + e.Name()).Tooltip(tip).Disabled(busy)
			remove.OnClick(func() {
				v.removeZoom = zoomFromTrigger(remove)
				w.askRemoveHostFile(e)
			})
		})
	}
}

// hostFileMenu is the context menu of a row.
func (w *workspace) hostFileMenu(m *ui.Menu, f *hostFileBrowser, v *hostFilesView, e fs.FileInfo) {
	switch {
	case e.IsDir():
		if m.Item("打开").Chosen() {
			w.viewHostFile(e)
		}
	case e.Mode().IsRegular():
		if m.Item("编辑").Chosen() {
			w.viewHostFile(e)
		}
		if m.Item("下载…").Chosen() {
			w.pickHostDownload(e)
		}
	}
	if m.Item("删除…").Chosen() {
		v.removeZoom = dialogZoom{}
		w.askRemoveHostFile(e)
	}
}

func (w *workspace) hostFileStatus(c *ui.Context, f *hostFileBrowser) {
	t := c.Theme()
	ui.Row(c).Padding(8, 16).Gap(10).AlignItems(ui.Center).Children(func() {
		switch {
		case f.problem != "":
			ui.Text(c, f.problem).Role(ui.RoleAlert).TextColor(t.Danger).Grow(1).MinWidth(0)
		case f.busy != "":
			hostFileProgress(c, f)
		default:
			note := fmt.Sprintf("共 %d 项", len(f.entries))
			if f.status != "" {
				note = f.status
			}
			ui.Text(c, note).TextColor(t.TextMuted).SingleLine().Ellipsis("…")
		}
	})
}

// hostFileProgress shows a transfer as far as it is known: total < 0 is
// work of unknown length, a sliding bar.
func hostFileProgress(c *ui.Context, f *hostFileBrowser) {
	value, detail := -1.0, f.busy
	if f.total >= 0 {
		value = 1
		if f.total > 0 {
			value = float64(f.done) / float64(f.total)
		}
		detail = fmt.Sprintf("%s %s / %s（%d%%）", f.busy, hostFileSize(f.done), hostFileSize(f.total), int(value*100+0.5))
	}
	ui.Progress(c, value).Width(160).Shrink(0).Label(detail)
	ui.Text(c, detail).TextColor(c.Theme().TextMuted).SingleLine().Ellipsis("…")
}

// hostFileRemoveDialog asks again before the controller deletes. Clearing
// f.remove is the cancel, whichever way the dialog closes.
func (w *workspace) hostFileRemoveDialog(c *ui.Context, f *hostFileBrowser, v *hostFilesView) {
	if f.remove == "" {
		v.removeZoom = dialogZoom{}
		return
	}
	t := c.Theme()
	cancel := func() { f.remove = "" }
	note := "将删除远程主机上的这个文件，此操作无法撤销。"
	if e, ok := hostFileEntry(f, f.remove); ok {
		switch {
		case e.IsDir():
			note = "只删除空目录，不会删除目录中的任何内容；非空目录会删除失败。"
		case e.Mode()&fs.ModeSymlink != 0:
			note = "只删除链接本身，不会影响它指向的文件。"
		}
	}
	zoomDialog(c, &v.removeZoom, zoomDialogOptions{title: "删除文件", description: note, width: 460, alert: true, close: cancel}, func(_ ui.Element) {
		ui.Text(c, "删除「"+path.Base(f.remove)+"」？").Role(ui.RoleHeading).FontSize(18).FontWeight(600).Padding(16, 24, 0).SingleLine().Ellipsis("…")
		ui.Text(c, note).Padding(8, 24, 0).TextColor(t.TextMuted)
		ui.Text(c, f.remove).Font("Menlo").FontSize(12).SingleLine().TruncateMiddle().Padding(0, 24).TextColor(t.TextMuted)
		ui.Row(c).Padding(16, 24).Gap(8).Justify(ui.End).Children(func() {
			ui.Button(c, "取消").AutoFocus().OnClick(cancel)
			ui.Button(c, "删除").TextColor(t.Danger).OnClick(w.confirmRemoveHostFile)
		})
	})
}

// hostFileDiscardDialog asks before the controller drops unsaved edits;
// f.discard=false is the cancel.
func (w *workspace) hostFileDiscardDialog(c *ui.Context, f *hostFileBrowser, v *hostFilesView) {
	if !f.discard {
		v.discardZoom = dialogZoom{}
		return
	}
	t := c.Theme()
	cancel := func() { f.discard = false }
	title := "放弃未保存的修改？"
	if d := f.editor; d != nil {
		title = "放弃对「" + path.Base(d.path) + "」的修改？"
	}
	zoomDialog(c, &v.discardZoom, zoomDialogOptions{title: "放弃修改", description: "未保存的修改将丢失。", width: 440, alert: true, close: cancel}, func(_ ui.Element) {
		ui.Text(c, title).Role(ui.RoleHeading).FontSize(18).FontWeight(600).Padding(16, 24, 0).SingleLine().Ellipsis("…")
		ui.Text(c, "未保存的修改将丢失。").Padding(8, 24, 0).TextColor(t.TextMuted)
		ui.Row(c).Padding(16, 24).Gap(8).Justify(ui.End).Children(func() {
			ui.Button(c, "继续编辑").AutoFocus().OnClick(cancel)
			ui.Button(c, "放弃修改").TextColor(t.Danger).OnClick(w.discardHostEdits)
		})
	})
}

func hostFileEntry(f *hostFileBrowser, p string) (fs.FileInfo, bool) {
	for _, e := range f.entries {
		if path.Join(f.dir, e.Name()) == p {
			return e, true
		}
	}
	return nil, false
}

var (
	hostFolderIcon = screenshotIcon("M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2Z")
	hostDocuIcon   = screenshotIcon("M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8ZM14 3v5h5")
	hostLinkIcon   = screenshotIcon("M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7")
)

func hostFileIcon(e fs.FileInfo) *ui.SVG {
	switch {
	case e.IsDir():
		return hostFolderIcon
	case e.Mode()&fs.ModeSymlink != 0:
		return hostLinkIcon
	default:
		return hostDocuIcon
	}
}

// hostFileMode writes the mode as ls does; Go marks a link with L.
func hostFileMode(m fs.FileMode) string {
	return strings.Replace(m.String(), "L", "l", 1)
}

func hostFileModTime(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("2006-01-02 15:04")
}

func hostFileSize(n int64) string {
	v := float64(n)
	switch {
	case n < 1<<10:
		return strconv.FormatInt(n, 10) + " B"
	case n < 1<<20:
		return strconv.FormatFloat(v/(1<<10), 'f', 1, 64) + " KB"
	case n < 1<<30:
		return strconv.FormatFloat(v/(1<<20), 'f', 1, 64) + " MB"
	default:
		return strconv.FormatFloat(v/(1<<30), 'f', 1, 64) + " GB"
	}
}
