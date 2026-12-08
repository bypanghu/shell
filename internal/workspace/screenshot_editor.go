package workspace

import (
	"fmt"
	"image"
	"math"
	"strings"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type shotEditor struct {
	shotColorPicker
	shotPixelHUD
	active                       *shotEditSurface
	preview                      shotEditSurface
	refreshSurfaces              func()
	focusCanvas                  func()
	hoverSurface, gestureSurface *shotEditSurface
	hideControls                 bool
	win                          *mygo.Window
	doc                          shotDocument
	bitmaps                      shotBitmaps
	exported                     int // last copied, saved or pinned history position; -1 if its branch was discarded
	size                         ui.Rect
	canvasOrigin                 ui.Point
	textZoom, discardZoom        dialogZoom
	draft                        *shotEdit
	drag                         *shotDrag
	selected                     int
	tool                         shotTool
	ink                          ui.Color
	weight                       int
	status                       string
	busy, typing, discarding     bool
	textValue, textProblem       string

	// Native destinations in production; tests can exercise the same export
	// without writing the real clipboard or displaying a save dialog. Pinning
	// hands the final raster to the desktop at its on-screen rectangle instead.
	outputOptions func() config.ScreenshotOutput
	deliver       func(png []byte, copyImage bool) (bool, error)
	pin           func(img *image.RGBA, bounds mygo.Rectangle)
	closeWindow   func()
}

func newShotEditor(img *image.RGBA) *shotEditor {
	e := &shotEditor{doc: shotDocument{original: img}, ink: ui.Hex("#ef4444"), tool: shotArrow, weight: 1}
	e.bitmaps = e.doc.bitmaps()
	return e
}

func (e *shotEditor) shortcuts(c *ui.Context, surface *shotEditSurface) {
	if !e.typing && !e.discarding && !e.choosingColor {
		c.OnShortcut(0, ui.KeyH, func() {
			// The key window and the screen under the pointer need not coincide.
			hover := e.hoverSurface
			if hover == nil {
				hover = surface
			}
			e.bindSurface(hover)
			e.copyHoveredHEX(&hover.pixelPointer)
		})
	}
	if e.samplingColor {
		c.OnShortcut(0, ui.KeyEscape, e.cancelSampling)
	}
	if !e.typing && !e.discarding && !e.choosingColor && !e.samplingColor {
		c.OnShortcut(0, ui.KeyV, func() { e.selectTool(shotSelect) })
		c.OnShortcut(0, ui.KeyTab, func() { e.hideControls = !e.hideControls; e.refreshOverlay() })
		if _, ok := e.selectedAnnotation(); ok {
			c.OnShortcut(0, ui.KeyDelete, e.deleteAnnotation)
			c.OnShortcut(0, ui.KeyBackspace, e.deleteAnnotation)
		}
		c.OnShortcut(ui.Cmd, ui.KeyZ, func() { e.step(-1) })
		c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyZ, func() { e.step(1) })
		c.OnShortcut(ui.Cmd, ui.KeyC, func() { e.export(true) })
		c.OnShortcut(ui.Cmd, ui.KeyS, func() { e.export(false) })
		c.OnShortcut(0, ui.KeyEnter, func() { e.exportAndClose(true) })
		c.OnShortcut(0, ui.KeyP, e.pinToScreen)
		c.OnShortcut(0, ui.KeyEscape, func() {
			if e.draft != nil || e.drag != nil {
				e.cancel()
			} else {
				e.close()
			}
		})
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
	if e.samplingColor {
		return "点击截图取色 · Esc 取消"
	}
	if e.status != "" {
		return e.status
	}
	switch e.tool {
	case shotSelect:
		return "点击选择 · 拖动移动 · 双击编辑文字 · Delete 删除"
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

func (e *shotEditor) commit(m shotEdit) { e.showRevision(e.doc.commit(m), true) }

func (e *shotEditor) close() {
	if e.busy || e.discarding || e.choosingColor {
		return
	}
	e.cancelSampling()
	e.cancel()
	if e.closeWindow != nil {
		e.closeWindow()
	}
}

func (e *shotEditor) cancel() {
	e.draft = nil
	e.drag = nil
	e.typing = false
	e.textValue = ""
	e.textProblem = ""
	e.cancelSampling()
}

func (e *shotEditor) step(delta int) {
	if e.busy || e.choosingColor || e.discarding || e.samplingColor {
		return
	}
	if e.draft != nil || e.drag != nil {
		e.cancel()
		return
	}
	e.status = ""
	next := e.doc
	next.cursor = min(len(next.history), max(0, next.cursor+delta))
	e.showRevision(next, false)
}

func (e *shotEditor) begin(x, y float32) bool {
	if e.busy || e.draft != nil || e.discarding {
		return false
	}
	v := e.viewport()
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
	if e.busy || e.discarding || e.choosingColor || e.typing {
		return false
	}
	if e.samplingColor {
		return e.sampleColorPointer(ev)
	}
	if e.tool == shotSelect {
		return e.selectionPointer(ev)
	}
	if e.tool == shotText {
		if e.drag != nil {
			return e.selectionPointer(ev)
		}
		if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
			r := e.doc.current()
			v := e.viewport()
			if pos, inside := v.pixel(ev.X, ev.Y); inside {
				if m := r.annotation(r.hitAnnotation(pos, v.scale)); m != nil && m.tool == shotText {
					return e.selectionPointer(ev)
				}
			}
			e.selected = 0
		}
	}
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
				if _, inside := e.viewport().pixel(ev.X, ev.Y); inside {
					e.typing = true
				} else {
					e.cancel()
				}
			}
			return true
		}
		pos, _ := e.viewport().pixel(ev.X, ev.Y)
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
		e.commit(*m)
		return true
	}
	return false
}

func (e *shotEditor) textDialog(c *ui.Context) {
	title, action := "添加文字", "添加"
	if e.draft != nil && e.draft.id != 0 {
		title, action = "编辑文字", "应用"
	}
	zoomDialog(c, &e.textZoom, zoomDialogOptions{title: title, width: 420, outside: true, close: e.cancel}, func(panel ui.Element) {
		panel.Padding(20).Gap(12)
		ui.Column(c).Gap(12).Children(func() {
			ui.Text(c, title).Bold()
			c.Key("shot-text-input")
			ui.TextInput(c, &e.textValue).Label("文字").Placeholder("输入标注内容").AutoFocus().OnSubmit(e.addText)
			if e.textProblem != "" {
				ui.Text(c, e.textProblem).TextColor(c.Theme().Danger)
			}
			ui.Row(c).Gap(8).Children(func() {
				ui.Spacer(c)
				ui.Button(c, "取消").OnClick(e.cancel)
				ui.PrimaryButton(c, action).OnClick(e.addText)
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
	if m := e.draft; m != nil {
		if m.id != 0 && s == "" {
			e.textProblem = "请输入标注内容。"
			return
		}
		if s == "" || s == m.text {
			e.cancel()
			return
		}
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

func (e *shotEditor) needsColor() bool {
	m, selected := e.selectedAnnotation()
	if selected {
		return m.tool != shotBlur && m.tool != shotCover
	}
	return e.tool != shotCrop && e.tool != shotCover && e.tool != shotBlur && e.tool != shotSelect
}

func (e *shotEditor) needsWeight() bool {
	return e.tool != shotCrop && e.tool != shotCover && e.tool != shotSelect
}

func (e *shotEditor) toolbarWidth() float32 {
	_, selected := e.selectedAnnotation()
	colorOn, weightOn := e.needsColor(), e.needsWeight()
	w := float32(451) // tools, undo/redo, pin, save, copy
	if colorOn {
		w += 169
	}
	if weightOn {
		w += 81
	}
	if selected {
		w += 31
	}
	if colorOn || weightOn || selected {
		w += 4
	}
	return w
}

func (e *shotEditor) toolbar(c *ui.Context) {
	theme := c.Theme()
	ui.Row(c).AlignItems(ui.Center).Padding(0, 8).Gap(3).Children(func() {
		for _, t := range shotTools {
			tip := string(t.tool)
			if t.tool == shotSelect {
				tip = "选择 V"
			}
			b := ui.ButtonBase(c).Key(t.tool).Label(string(t.tool)).Tooltip(tip).Size(28, 28).Radius(theme.Radius).AlignItems(ui.Center).Justify(ui.Center).Disabled(e.busy)
			if e.tool == t.tool {
				b.Background(theme.Accent).TextColor(theme.AccentText).Selected(true)
			} else {
				b.TextColor(theme.Text)
				applyControlFeedback(b, theme, false)
			}
			b.Children(func() {
				if t.icon != nil {
					ui.Icon(c, t.icon).Size(16, 16)
				}
			}).OnClick(func() { e.selectTool(t.tool); e.refocusCanvas() })
		}

		m, selected := e.selectedAnnotation()
		colorOn, weightOn := e.needsColor(), e.needsWeight()
		if colorOn || weightOn || selected {
			ui.Box(c).Width(1).Height(18).Background(theme.Border)
		}
		if colorOn {
			ink := e.ink
			if selected && m.tool != shotBlur && m.tool != shotCover {
				ink = m.color
			}
			for _, swatch := range []struct{ name, hex string }{{"红色", "#ef4444"}, {"黄色", "#facc15"}, {"绿色", "#16a34a"}, {"蓝色", "#2563eb"}, {"黑色", "#000000"}, {"白色", "#ffffff"}} {
				color := ui.Hex(swatch.hex)
				b := ui.ButtonBase(c).Key(swatch.name).Label(swatch.name).Tooltip(swatch.name).Size(20, 24).Radius(theme.Radius).AlignItems(ui.Center).Justify(ui.Center).Selected(ink == color).Disabled(e.busy || e.samplingColor)
				if ink == color {
					b.Border(2, theme.Focus)
				} else {
					applyControlFeedback(b, theme, false)
				}
				b.Children(func() { ui.Box(c).Size(12, 12).Radius(6).Background(color).Border(1, theme.Border) }).OnClick(func() { e.setAnnotationColor(color); e.refocusCanvas() })
			}
			cb := ui.ButtonBase(c).Key("pick-color").Label("色号").Tooltip("选择标注色号").Size(28, 28).Radius(theme.Radius).AlignItems(ui.Center).Justify(ui.Center).Disabled(e.busy || e.drag != nil || e.samplingColor)
			applyControlFeedback(cb, theme, false)
			cb.Children(func() {
				ui.Box(c).Size(16, 16).Radius(4).Background(ink).Border(1, theme.Border)
			}).OnClick(e.pickColor)
		}
		if weightOn {
			labels := []string{"细", "中", "粗"}
			if e.tool == shotText {
				labels = []string{"小", "中", "大"}
			} else if e.tool == shotBlur {
				labels = []string{"弱", "中", "强"}
			}
			for i, label := range labels {
				b := ui.ButtonBase(c).Key("weight-"+label).Label(label).Tooltip(label).Size(24, 24).Radius(theme.Radius).AlignItems(ui.Center).Justify(ui.Center).Selected(e.weight == i).Disabled(e.busy)
				ink := theme.Text
				if e.weight == i {
					ink = theme.Accent
					b.Background(theme.SurfacePressed)
				} else {
					applyControlFeedback(b, theme, false)
				}
				b.TextColor(ink).Children(func() {
					if e.tool == shotText || e.tool == shotBlur {
						ui.Text(c, label).FontSize(12)
						return
					}
					thickness := float32(1 + i*2)
					ui.Box(c).Size(16, thickness).Radius(thickness / 2).Background(ink)
				}).OnClick(func() { e.weight = i; e.refocusCanvas() })
			}
		}
		if selected {
			db := ui.ButtonBase(c).Key("delete-annotation").Label("删除标注").Tooltip("删除标注 · Delete").Size(28, 28).Radius(theme.Radius).AlignItems(ui.Center).Justify(ui.Center).Disabled(e.busy || e.drag != nil || e.samplingColor)
			applyControlFeedback(db, theme, false)
			db.Children(func() { ui.Icon(c, shotDeleteIcon).Size(16, 16).TextColor(theme.Danger) }).OnClick(func() { e.deleteAnnotation(); e.refocusCanvas() })
		}

		ui.Box(c).Width(1).Height(18).Background(theme.Border)
		for _, a := range []struct {
			label string
			delta int
			icon  *ui.SVG
		}{{"撤销", -1, shotUndoIcon}, {"重做", 1, shotRedoIcon}} {
			help := a.label + " " + screenshotShortcutLabel(shotUndoKey())
			if a.delta > 0 {
				help = a.label + " " + screenshotShortcutLabel("shift+"+shotUndoKey())
			}
			b := ui.ButtonBase(c).Key(a.label).Label(a.label).Tooltip(help).Size(28, 28).Radius(theme.Radius).AlignItems(ui.Center).Justify(ui.Center).
				Disabled(e.busy || e.doc.cursor+a.delta < 0 || e.doc.cursor+a.delta > len(e.doc.history))
			applyControlFeedback(b, theme, false)
			b.Children(func() { ui.Icon(c, a.icon).Size(16, 16).TextColor(theme.Text) }).OnClick(func() { e.step(a.delta); e.refocusCanvas() })
		}

		pb := ui.ButtonBase(c).Key("pin-screen").Label("置顶").Tooltip("置顶到屏幕原位 · P").Size(28, 28).Radius(theme.Radius).AlignItems(ui.Center).Justify(ui.Center).Disabled(!e.canPin())
		applyControlFeedback(pb, theme, false)
		pb.Children(func() { ui.Icon(c, shotPinIcon).Size(16, 16).TextColor(theme.Text) }).OnClick(func() { e.pinToScreen(); e.refocusCanvas() })

		sb := ui.ButtonBase(c).Key("save-png").Label("保存 PNG…").Tooltip("保存 PNG").Size(28, 28).Radius(theme.Radius).AlignItems(ui.Center).Justify(ui.Center).Disabled(!e.canExport())
		applyControlFeedback(sb, theme, false)
		sb.Children(func() { ui.Icon(c, shotSaveIcon).Size(16, 16).TextColor(theme.Text) }).OnClick(func() { e.exportAndClose(false); e.refocusCanvas() })

		cp := ui.ButtonBase(c).Key("copy-png").Label("复制图片").Tooltip("复制图片 · Enter").Size(28, 28).Radius(theme.Radius).AlignItems(ui.Center).Justify(ui.Center).Background(theme.Accent).TextColor(theme.AccentText).Disabled(!e.canExport())
		cp.Children(func() { ui.Icon(c, shotCopyIcon).Size(16, 16) }).OnClick(func() { e.exportAndClose(true); e.refocusCanvas() })
	})
}

func (e *shotEditor) refocusCanvas() {
	if e.focusCanvas != nil {
		e.focusCanvas()
	}
}
