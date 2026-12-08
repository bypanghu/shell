package workspace

import (
	"image"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// All participating screens share one document, but each has its own origin,
// pointer and UI tree. Bind the originating surface again in input/paint hooks:
// a frame on another screen may have run since the element was built.
type shotEditSurface struct {
	host         *shotOverlayHost
	size         ui.Rect
	origin       ui.Point
	pixelPointer shotPixelPointer
	canvasHandle ui.Handle
}

func (w *workspace) mountScreenshotOverlayEditor(img *image.RGBA, hosts []shotOverlayHost, dismiss func()) {
	e := newShotEditor(img)
	e.outputOptions = func() config.ScreenshotOutput { return w.settings.ScreenshotOutput }
	e.closeWindow = dismiss
	e.deliver = e.deliverPNG
	e.pin = w.pinScreenshot
	e.refreshSurfaces = func() {
		for _, h := range hosts {
			if !h.Window.IsDestroyed() {
				h.Window.Invalidate()
			}
		}
	}
	e.invalidatePixelHUD = e.refreshSurfaces
	for i := range hosts {
		h := &hosts[i]
		if h.Controls {
			e.win = h.Window
		}
		surface := &shotEditSurface{host: h}
		h.SetView(func(c *ui.Context) {
			w.themeFrame(c)
			c.Root().Background(ui.Transparent)
			e.overlayView(c, surface)
		})
		h.Window.OnClose(func(event *mygo.CloseEvent) { event.PreventDefault(); e.close(); e.refreshOverlay() })
		h.Window.OnBlur(func() {
			surface.pixelPointer = shotPixelPointer{}
			if e.gestureSurface == surface && !e.typing && (e.drag != nil || e.draft != nil || e.samplingColor) {
				e.cancel()
				e.refreshOverlay()
			}
		})
	}
}

func (e *shotEditor) refreshOverlay() {
	if e.refreshSurfaces != nil {
		e.refreshSurfaces()
	}
}

func (e *shotEditor) bindSurface(s *shotEditSurface) {
	e.active = s
	e.size, e.canvasOrigin = s.size, s.origin
	if h := s.host; h != nil {
		e.pixelPosition, e.pixelAt = h.PixelPosition, h.PixelAt
	}
}

func (e *shotEditor) viewport() shotViewport {
	b := e.doc.bounds()
	if e.active == nil || e.active.host == nil {
		return fitShot(e.size, b)
	}
	// Map the uncropped image to the frozen desktop in logical points. Never
	// recenter after a crop, and never fit the image around floating controls.
	r := e.active.host.Selection
	original := e.doc.original.Bounds()
	scale := r.W / float32(original.Dx())
	offset := b.Min.Sub(original.Min)
	return shotViewport{bounds: b, scale: scale, left: r.X + float32(offset.X)*scale, top: r.Y + float32(offset.Y)*scale}
}

func (e *shotEditor) overlayView(c *ui.Context, s *shotEditSurface) {
	e.bindSurface(s)
	controls := s.host == nil || s.host.Controls
	e.shortcuts(c, s)
	ui.Box(c).Grow(1).Children(func() {
		e.canvas(c, s)
		if controls && !e.hideControls {
			e.floatingControls(c, s)
		}
	})
	if !controls {
		return
	}
	if e.typing {
		e.textDialog(c.Key("screenshot text dialog"))
	}
	if e.choosingColor {
		e.colorDialog(c.Key("shot-color-dialog"))
	}
	if e.discarding {
		e.discardDialog(c.Key("screenshot discard dialog"))
	}
}

// Headless previews use the same canvas and controls, fitted into the tester.
func (e *shotEditor) view(c *ui.Context) { e.overlayView(c, &e.preview) }

func (e *shotEditor) canvas(c *ui.Context, s *shotEditSurface) {
	canvas := ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Bind(&s.canvasHandle).Focusable().FocusRing(false).Cursor(ui.CursorCrosshair).Label("截图画布").Key("shot-canvas")
	e.focusCanvas = func() { s.canvasHandle.Focus() }
	canvas.HandleInput(func(ev ui.InputEvent) bool {
		e.bindSurface(s)
		prev := s.pixelPointer
		e.trackPixelPointer(&s.pixelPointer, ev)
		if s.pixelPointer.over {
			e.hoverSurface = s
		}
		if ev.Kind == ui.InputPointerDown {
			e.gestureSurface = s
			s.canvasHandle.Focus()
		}
		handled := e.pointer(ev)
		if handled && ev.Button >= 0 {
			if e.typing && s.host != nil && !s.host.Controls && e.win != nil {
				e.textZoom = dialogZoom{}
				e.win.Focus()
			}
			e.refreshOverlay()
		} else if ev.Kind == ui.InputPointerMove && s.pixelPointer != prev {
			e.refreshOverlay()
		}
		return handled
	}).Draw(func(p *ui.Painter, r ui.Rect) {
		s.size, s.origin = ui.Rect{W: r.W, H: r.H}, ui.Point{X: r.X, Y: r.Y}
		e.bindSurface(s)
		if r.W <= 0 || r.H <= 0 {
			return
		}
		v := e.viewport()
		v.left += r.X
		v.top += r.Y
		if s.host != nil {
			e.shadeCroppedArea(p, v)
		}
		draft := e.draft
		if e.typing {
			draft = nil
		}
		e.doc.draw(p, v, draft, e.movedAnnotation(), e.bitmaps)
		e.drawCropMask(p, v)
		e.drawAnnotationSelection(p, v)
		if s.host != nil {
			p.Stroke(v.rect(v.bounds), p.Theme().Focus, 0, 1)
		}
		e.drawPixelHUD(p, r, p.Theme(), &s.pixelPointer)
	})
	e.syncPixelPointer(&s.pixelPointer, canvas)
}

func (e *shotEditor) shadeCroppedArea(p *ui.Painter, v shotViewport) {
	// The frozen panels already dim the area outside the original selection.
	// A subsequent crop needs the same treatment inside that original hole.
	b, keep := e.doc.original.Bounds(), v.bounds
	if b == keep {
		return
	}
	paintShotShade(p, v, b, keep)
}

func (e *shotEditor) floatingControls(c *ui.Context, s *shotEditSurface) {
	width, height := c.Size()
	const gap, panelHeight = float32(10), float32(42)
	w := min(e.toolbarWidth(), max(1, width-2*gap))
	x, y := (width-w)/2, max(gap, height-panelHeight-gap)
	if s.host != nil {
		r := e.viewport().rect(e.doc.bounds())
		x = max(gap, min(width-w-gap, r.X+(r.W-w)/2))
		y = r.Y + r.H + gap
		if y+panelHeight > height-gap {
			y = max(gap, height-panelHeight-gap)
		}
	}
	theme := c.Theme()
	ui.Row(c).Absolute().Left(x).Top(y).Width(w).Height(panelHeight).Background(theme.Surface).Radius(panelCornerRadius).Border(1, theme.Border).Clip().Children(func() {
		ui.ScrollHorizontal(c).Scrollbars(false).Grow(1).Height(panelHeight).Children(func() { e.toolbar(c) })
	})
}
