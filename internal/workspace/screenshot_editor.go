package workspace

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type shotEditor struct {
	win                      *mygo.Window
	doc                      shotDocument
	bitmaps                  shotBitmaps
	exported                 int // last copied/saved history position; -1 if its branch was discarded
	size                     ui.Rect
	canvasOrigin             ui.Point
	textZoom, discardZoom    dialogZoom
	draft                    *shotEdit
	tool                     shotTool
	ink                      ui.Color
	weight                   int
	status                   string
	busy, typing, discarding bool
	textValue, textProblem   string

	// Native destinations in production; tests can exercise the same export
	// without writing the real clipboard or displaying a save dialog.
	deliver     func(png []byte, copyImage bool) (bool, error)
	closeWindow func()
}

func newShotEditor(img *image.RGBA) *shotEditor {
	e := &shotEditor{doc: shotDocument{original: img}, ink: ui.Hex("#ef4444"), tool: shotArrow, weight: 1}
	e.bitmaps = e.doc.bitmaps()
	return e
}

func (w *workspace) openScreenshotEditor(img *image.RGBA) {
	e := newShotEditor(img)
	win := mygo.NewWindow(mygo.WindowOptions{Title: "编辑截图", Width: 960, Height: 680, MinWidth: 720, MinHeight: 400, Content: ui.View(func(c *ui.Context) {
		w.themeFrame(c)
		e.view(c)
	})})
	if win == nil || win.IsDestroyed() {
		w.notify("无法打开截图编辑窗口")
		return
	}
	e.win = win
	e.closeWindow = win.Destroy // user closes are intercepted; an accepted close isn't
	e.deliver = e.deliverPNG
	if w.shots.editors == nil {
		w.shots.editors = map[*mygo.Window]struct{}{}
	}
	w.shots.editors[win] = struct{}{}
	win.OnClose(func(ev *mygo.CloseEvent) { ev.PreventDefault(); e.close(); win.Invalidate() })
	win.OnBlur(func() {
		if e.draft != nil && !e.typing {
			e.cancel()
			win.Invalidate()
		}
	})
	win.OnClosed(func() { delete(w.shots.editors, win) })
	win.Focus()
}

func (e *shotEditor) view(c *ui.Context) {
	theme := c.Theme()
	if !e.typing && !e.discarding {
		c.OnShortcut(ui.Cmd, ui.KeyZ, func() { e.step(-1) })
		c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() { e.step(1) })
		c.OnShortcut(ui.Cmd, ui.KeyC, func() { e.export(true) })
		c.OnShortcut(ui.Cmd, ui.KeyS, func() { e.export(false) })
		c.OnShortcut(0, ui.KeyEscape, func() {
			if e.draft != nil {
				e.cancel()
			} else {
				e.close()
			}
		})
	}
	ui.Column(c).Grow(1).Background(theme.Background).Children(func() {
		e.toolbar(c)
		ui.Box(c).Grow(1).MinHeight(0).Margin(12, 16).Cursor(ui.CursorCrosshair).Label("截图画布").Key("shot-canvas").
			HandleInput(e.pointer).Draw(func(p *ui.Painter, r ui.Rect) {
			e.size = ui.Rect{W: r.W, H: r.H}
			e.canvasOrigin = ui.Point{X: r.X, Y: r.Y}
			if r.W <= 0 || r.H <= 0 {
				return
			}
			v := fitShot(r, e.doc.bounds())
			v.left += r.X
			v.top += r.Y
			e.doc.draw(p, v, e.draft, e.bitmaps)
		})
		ui.Row(c).PaddingX(16).Gap(16).Children(func() {
			ui.Text(c, e.dimensions()).TextColor(theme.TextMuted)
			ui.Spacer(c)
			ui.Text(c, e.instructions()).TextColor(theme.TextMuted)
		})
		e.options(c)
	})
	if e.typing {
		e.textDialog(c.Key("screenshot text dialog"))
	}
	if e.discarding {
		e.discardDialog(c.Key("screenshot discard dialog"))
	}
}

func (e *shotEditor) dimensions() string {
	r := e.doc.bounds()
	if e.draft != nil && e.draft.tool == shotCrop {
		r = e.draft.rect()
	}
	return fmt.Sprintf("%d × %d px", r.Dx(), r.Dy())
}

func (e *shotEditor) instructions() string {
	if e.status != "" {
		return e.status
	}
	switch e.tool {
	case shotText:
		return "点击图片，指定文字的左上角"
	case shotCrop:
		return "拖动框选要保留的区域，松开裁切"
	case shotBlur:
		return "拖动框选模糊区域。敏感信息请用「遮盖」"
	case shotCover:
		return "拖动框选，用不透明黑色遮盖内容"
	default:
		return "在图片上拖动绘制 · " + screenshotShortcutLabel(shotUndoKey()) + " 撤销"
	}
}

func shotUndoKey() string {
	if ui.Cmd == ui.Super {
		return "meta+z"
	}
	return "ctrl+z"
}

func (e *shotEditor) commit(m shotEdit) {
	if e.exported > e.doc.cursor {
		e.exported = -1
	}
	// Remove the UI bitmaps of any redo history that was discarded.
	for _, edit := range e.doc.history[e.doc.cursor:] {
		if edit.blur != nil {
			delete(e.bitmaps.blur, edit.blur)
		}
	}
	e.doc.commit(m)
	e.bitmaps.apply(m)
}

func (e *shotEditor) close() {
	if e.busy || e.discarding {
		return
	}
	if e.doc.cursor == e.exported && !e.typing && e.draft == nil {
		if e.closeWindow != nil {
			e.closeWindow()
		}
	} else {
		e.discardZoom = dialogZoom{}
		e.discarding = true
	}
}

func (e *shotEditor) cancel() { e.draft = nil; e.typing = false; e.textValue = ""; e.textProblem = "" }
func (e *shotEditor) step(delta int) {
	if e.busy {
		return
	}
	if e.draft != nil {
		e.cancel()
		return
	}
	e.status = ""
	e.doc.cursor = min(len(e.doc.history), max(0, e.doc.cursor+delta))
}

func (e *shotEditor) begin(x, y float32) bool {
	if e.busy || e.draft != nil || e.discarding {
		return false
	}
	v := fitShot(e.size, e.doc.bounds())
	pos, inside := v.pixel(x, y)
	if !inside {
		return false
	}
	width := []float32{2, 3, 5}[e.weight]
	if e.tool == shotText {
		width = []float32{14, 20, 30}[e.weight]
		e.textZoom = zoomFromPoint(e.canvasOrigin.X+x, e.canvasOrigin.Y+y)
	}
	e.status = ""
	e.draft = &shotEdit{tool: e.tool, color: e.ink, width: width / v.scale, from: pos, to: pos}
	return true
}

func (e *shotEditor) pointer(ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputPointerDown:
		return ev.Button == 0 && e.begin(ev.X, ev.Y)
	case ui.InputPointerMove, ui.InputPointerUp:
		m := e.draft
		if m == nil || e.typing || ev.Button != 0 {
			return false
		}
		if m.tool == shotText {
			if ev.Kind == ui.InputPointerUp {
				if _, inside := fitShot(e.size, e.doc.bounds()).pixel(ev.X, ev.Y); inside {
					e.typing = true
				} else {
					e.cancel()
				}
			}
			return true
		}
		pos, _ := fitShot(e.size, e.doc.bounds()).pixel(ev.X, ev.Y)
		if m.tool == shotPen && pos != m.to {
			m.points = append(m.points, pos)
		}
		m.to = pos
		if ev.Kind != ui.InputPointerUp {
			return true
		}
		e.draft = nil
		switch m.tool {
		case shotPen, shotLine, shotArrow:
			if m.from == m.to && len(m.points) == 0 {
				return true
			}
		default:
			if m.rect().Empty() {
				return true
			}
		}
		if m.tool == shotBlur {
			e.blur(*m)
		} else {
			e.commit(*m)
		}
		return true
	}
	return false
}

func (e *shotEditor) textDialog(c *ui.Context) {
	zoomDialog(c, &e.textZoom, zoomDialogOptions{title: "添加文字", width: 420, outside: true, close: e.cancel}, func(panel ui.Element) {
		panel.Padding(20).Gap(12)
		ui.Column(c).Gap(12).Children(func() {
			ui.Text(c, "添加文字").Bold()
			c.Key("shot-text-input")
			ui.TextInput(c, &e.textValue).Label("文字").Placeholder("输入标注内容").AutoFocus().OnSubmit(e.addText)
			if e.textProblem != "" {
				ui.Text(c, e.textProblem).TextColor(c.Theme().Danger)
			}
			ui.Row(c).Gap(8).Children(func() {
				ui.Spacer(c)
				ui.Button(c, "取消").OnClick(e.cancel)
				ui.PrimaryButton(c, "添加").OnClick(e.addText)
			})
		})
	})
}

func (e *shotEditor) discardDialog(c *ui.Context) {
	const title = "丢弃截图更改？"
	const message = "当前版本尚未复制或保存，关闭后无法恢复。"
	cancel := func() { e.discarding = false }
	zoomDialog(c, &e.discardZoom, zoomDialogOptions{title: title, description: message, width: 380, alert: true, close: cancel}, func(panel ui.Element) {
		panel.Padding(20).Gap(12)
		ui.Text(c, title).Role(ui.RoleHeading).Bold().FontSize(c.Theme().FontSize + 1)
		ui.Text(c, message).TextColor(c.Theme().TextMuted)
		ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
			ui.Button(c, "继续编辑").OnClick(cancel)
			ui.PrimaryButton(c, "丢弃").AutoFocus().OnClick(func() {
				cancel()
				if e.closeWindow != nil {
					e.closeWindow()
				}
			})
		})
	})
}

func (e *shotEditor) addText() {
	s := strings.TrimSpace(e.textValue)
	if m := e.draft; m != nil && s != "" {
		width, height := ui.ShapeText(s, m.font(1), 0).Size()
		bounds := e.doc.bounds()
		last := bounds.Max.Sub(image.Pt(int(math.Ceil(float64(width))), int(math.Ceil(float64(height)))))
		if last.X < bounds.Min.X || last.Y < bounds.Min.Y {
			e.textProblem = "文字超出图片，请缩短内容或改用小号文字。"
			return
		}
		m.from = image.Pt(min(m.from.X, last.X), min(m.from.Y, last.Y))
		m.text = s
		e.commit(*m)
	}
	e.cancel()
}

func (e *shotEditor) toolbar(c *ui.Context) {
	ui.Row(c).AlignItems(ui.Center).Padding(10, 16).Gap(4).Background(c.Theme().Surface).Children(func() {
		for _, t := range shotTools {
			b := ui.ButtonBase(c).Key(t.tool).Label(string(t.tool)).Height(34).PaddingX(8).Gap(5).Radius(c.Theme().Radius).AlignItems(ui.Center).Disabled(e.busy)
			if e.tool == t.tool {
				b.Background(c.Theme().SurfacePressed).TextColor(c.Theme().Accent).Selected(true)
			} else {
				applyControlFeedback(b, c.Theme(), false)
			}
			b.Children(func() {
				if t.icon != nil {
					ui.Icon(c, t.icon).Size(16, 16)
				}
				ui.Text(c, string(t.tool))
			}).OnClick(func() { e.cancel(); e.status = ""; e.tool = t.tool })
		}
		ui.Spacer(c)
		for _, a := range []struct {
			label string
			delta int
			icon  *ui.SVG
		}{{"撤销", -1, shotUndoIcon}, {"重做", 1, shotRedoIcon}} {
			help := a.label + " " + screenshotShortcutLabel(shotUndoKey())
			if a.delta > 0 {
				help = a.label + " " + screenshotShortcutLabel("shift+"+shotUndoKey())
			}
			b := ui.ButtonBase(c).Key(a.delta).Label(a.label).Tooltip(help).Size(32, 32).Radius(c.Theme().Radius).AlignItems(ui.Center).Justify(ui.Center).
				Disabled(e.busy || e.doc.cursor+a.delta < 0 || e.doc.cursor+a.delta > len(e.doc.history))
			applyControlFeedback(b, c.Theme(), false)
			b.Children(func() { ui.Icon(c, a.icon).Size(16, 16) }).OnClick(func() { e.step(a.delta) })
		}
	})
}

func (e *shotEditor) options(c *ui.Context) {
	theme := c.Theme()
	ui.Row(c).Padding(12, 16).AlignItems(ui.Center).Gap(4).Children(func() {
		if e.tool != shotCrop && e.tool != shotCover {
			if e.tool != shotBlur {
				for _, swatch := range []struct{ name, hex string }{{"红色", "#ef4444"}, {"黄色", "#facc15"}, {"绿色", "#16a34a"}, {"蓝色", "#2563eb"}, {"黑色", "#000000"}, {"白色", "#ffffff"}} {
					color := ui.Hex(swatch.hex)
					b := ui.ButtonBase(c).Key(swatch.name).Label(swatch.name).Tooltip(swatch.name).Size(26, 26).Radius(theme.Radius).AlignItems(ui.Center).Justify(ui.Center).Selected(e.ink == color).Disabled(e.busy)
					if e.ink == color {
						b.Border(2, theme.Focus)
					} else {
						applyControlFeedback(b, theme, false)
					}
					b.Children(func() { ui.Box(c).Size(16, 16).Radius(8).Background(color).Border(1, theme.Border) }).OnClick(func() { e.ink = color })
				}
			}
			labels := []string{"细", "中", "粗"}
			if e.tool == shotText {
				labels = []string{"小", "中", "大"}
			} else if e.tool == shotBlur {
				labels = []string{"弱", "中", "强"}
			}
			for i, label := range labels {
				b := ui.Button(c, label).Key(i).Height(30).Selected(e.weight == i).Disabled(e.busy)
				if e.weight == i {
					b.Background(theme.SurfacePressed).TextColor(theme.Accent)
				}
				b.OnClick(func() { e.weight = i })
			}
		}
		ui.Spacer(c)
		ui.Button(c, "保存 PNG…").Disabled(e.busy).OnClick(func() { e.export(false) })
		ui.PrimaryButton(c, "复制图片").Disabled(e.busy).OnClick(func() { e.export(true) })
	})
}
