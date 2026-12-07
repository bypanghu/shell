package workspace

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
)

var shotSelectIcon = screenshotIcon("M4 3l16 9-7 1-3 7-6-17Z")

type shotDrag struct {
	original    *shotEdit
	anchor      image.Point
	preview     *shotEdit
	outlineOnly bool // don't show a moved object with stale dependent blur pixels
	started     bool
	x, y        float32
}

func (r shotRevision) hitAnnotation(point image.Point, scale float32) int {
	for i := len(r.layers) - 1; i >= 0; i-- {
		if m := r.layers[i]; m.hit(point, 5/scale) {
			return m.id
		}
	}
	return 0
}

func (m shotEdit) hit(p image.Point, tolerance float32) bool {
	stroke := tolerance + m.width/2
	a, b := shotXY(m.from), shotXY(m.to)
	switch m.tool {
	case shotPen:
		for _, q := range m.points {
			b := shotXY(q)
			if shotNearSegment(p, a, b, stroke) {
				return true
			}
			a = b
		}
	case shotLine, shotArrow:
		if shotNearSegment(p, a, b, stroke) {
			return true
		}
		if m.tool == shotArrow && a != b {
			left, right := shotArrowHead(a, b, m.width)
			return shotNearSegment(p, left, b, stroke) || shotNearSegment(p, right, b, stroke)
		}
	case shotBox:
		r := m.rect()
		return p.In(r.Inset(-int(math.Ceil(float64(tolerance))))) && !p.In(r.Inset(int(math.Ceil(float64(tolerance+m.width)))))
	case shotText, shotCover, shotBlur:
		return p.In(m.geometryBounds())
	}
	return false
}

func shotXY(p image.Point) [2]float32 { return [2]float32{float32(p.X), float32(p.Y)} }

func shotNearSegment(p image.Point, a, b [2]float32, tolerance float32) bool {
	x, y := float32(p.X)-a[0], float32(p.Y)-a[1]
	dx, dy := b[0]-a[0], b[1]-a[1]
	if length := dx*dx + dy*dy; length > 0 {
		t := max(0, min(1, (x*dx+y*dy)/length))
		x, y = x-t*dx, y-t*dy
	}
	return x*x+y*y <= tolerance*tolerance
}

func shotArrowHead(a, b [2]float32, width float32) (left, right [2]float32) {
	dx, dy := b[0]-a[0], b[1]-a[1]
	ratio := min(.5, 4*width/float32(math.Hypot(float64(dx), float64(dy))))
	dx, dy = dx*ratio, dy*ratio
	return [2]float32{b[0] - dx + dy*.55, b[1] - dy - dx*.55}, [2]float32{b[0] - dx - dy*.55, b[1] - dy + dx*.55}
}

func (m shotEdit) geometryBounds() image.Rectangle {
	r := m.rect()
	include := func(x, y float32) {
		r.Min.X = min(r.Min.X, int(math.Floor(float64(x))))
		r.Min.Y = min(r.Min.Y, int(math.Floor(float64(y))))
		r.Max.X = max(r.Max.X, int(math.Ceil(float64(x))))
		r.Max.Y = max(r.Max.Y, int(math.Ceil(float64(y))))
	}
	switch m.tool {
	case shotText:
		w, h := ui.ShapeText(m.text, m.font(1), 0).Size()
		return image.Rectangle{Min: m.from, Max: m.from.Add(image.Pt(int(math.Ceil(float64(w))), int(math.Ceil(float64(h)))))}
	case shotPen:
		for _, p := range m.points {
			include(float32(p.X), float32(p.Y))
		}
	case shotArrow:
		if m.from != m.to {
			a, b := shotArrowHead(shotXY(m.from), shotXY(m.to), m.width)
			include(a[0], a[1])
			include(b[0], b[1])
		}
	}
	if m.tool == shotPen || m.tool == shotLine || m.tool == shotArrow {
		r = r.Inset(-int(math.Ceil(float64(m.width / 2))))
	}
	return r
}

func (m shotEdit) translate(delta image.Point) *shotEdit {
	m.from = m.from.Add(delta)
	m.to = m.to.Add(delta)
	if len(m.points) > 0 {
		pts := make([]image.Point, len(m.points))
		for i, p := range m.points {
			pts[i] = p.Add(delta)
		}
		m.points = pts
	}
	return &m
}

func (e *shotEditor) selectedAnnotation() (shotEdit, bool) {
	if m := e.doc.current().annotation(e.selected); m != nil {
		return *m, true
	}
	return shotEdit{}, false
}

func (e *shotEditor) setAnnotationColor(color ui.Color) {
	if e.busy || e.drag != nil || e.draft != nil {
		return
	}
	e.ink = color
	if m, ok := e.selectedAnnotation(); ok && m.tool != shotBlur && m.tool != shotCover && m.color != color {
		m.color = color
		e.commit(m)
	}
}

func (e *shotEditor) deleteAnnotation() {
	if e.busy || e.drag != nil || e.draft != nil || e.discarding || e.choosingColor || e.samplingColor {
		return
	}
	e.showRevision(e.doc.remove(e.selected), true)
}

func (e *shotEditor) selectTool(tool shotTool) {
	if e.busy || e.discarding || e.choosingColor {
		return
	}
	e.cancel()
	e.status = ""
	e.tool = tool
	if tool != shotSelect {
		e.selected = 0
	}
	e.refreshOverlay()
}

func (e *shotEditor) selectionPointer(ev ui.InputEvent) bool {
	if ev.Button != 0 {
		return false
	}
	r := e.doc.current()
	v := e.viewport()
	pos, inside := v.pixel(ev.X, ev.Y)
	switch ev.Kind {
	case ui.InputPointerDown:
		e.status = ""
		e.selected = 0
		if !inside {
			return true
		}
		e.selected = r.hitAnnotation(pos, v.scale)
		i := r.annotationIndex(e.selected)
		if i >= 0 {
			m := r.layers[i]
			drag := &shotDrag{original: m, anchor: pos, preview: m, x: ev.X, y: ev.Y}
			for _, layer := range r.layers[i:] {
				if layer.tool == shotBlur {
					drag.outlineOnly = true
					break
				}
			}
			e.drag = drag
		}
		return true
	case ui.InputPointerMove, ui.InputPointerUp:
		drag := e.drag
		if drag == nil {
			return false
		}
		dx, dy := ev.X-drag.x, ev.Y-drag.y
		drag.started = drag.started || dx*dx+dy*dy >= 9
		if drag.started {
			delta := pos.Sub(drag.anchor)
			// Keep objects within the canvas when possible; objects partially
			// clipped by an earlier crop may move inward without jumping.
			b := drag.original.geometryBounds()
			delta.X = max(min(0, r.bounds.Min.X-b.Min.X), min(max(0, r.bounds.Max.X-b.Max.X), delta.X))
			delta.Y = max(min(0, r.bounds.Min.Y-b.Min.Y), min(max(0, r.bounds.Max.Y-b.Max.Y), delta.Y))
			if delta == (image.Point{}) {
				drag.preview = drag.original
			} else if drag.preview.from != drag.original.from.Add(delta) {
				drag.preview = drag.original.translate(delta)
			}
		}
		if ev.Kind == ui.InputPointerUp {
			e.drag = nil
			if drag.preview != drag.original {
				e.commit(*drag.preview)
			} else if !drag.started && inside && ev.Clicks == 2 && drag.original.tool == shotText {
				edit := *drag.original
				e.draft = &edit
				e.typing = true
				e.textValue = edit.text
				e.textZoom = zoomFromPoint(e.canvasOrigin.X+ev.X, e.canvasOrigin.Y+ev.Y)
			}
		}
		return true
	}
	return false
}

func (e *shotEditor) movedAnnotation() *shotEdit {
	if e.drag != nil && !e.drag.outlineOnly {
		return e.drag.preview
	}
	return nil
}

func (e *shotEditor) drawAnnotationSelection(p *ui.Painter, v shotViewport) {
	if e.tool != shotSelect || e.samplingColor {
		return
	}
	m := e.doc.current().annotation(e.selected)
	if e.drag != nil {
		m = e.drag.preview
	}
	if m == nil {
		return
	}
	bounds := m.geometryBounds().Intersect(v.bounds)
	if bounds.Empty() {
		return
	}
	r := v.rect(bounds)
	r.X -= 3
	r.Y -= 3
	r.W += 6
	r.H += 6
	p.Clip(v.rect(v.bounds), 0, func() {
		p.StrokeDashed(r, ui.RGB(0, 0, 0), 2, 3)
		p.StrokeDashed(r, ui.RGB(255, 255, 255), 2, 1)
	})
}
