package workspace

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
)

type shotTool string

const (
	shotCrop  shotTool = "裁切"
	shotPen   shotTool = "画笔"
	shotLine  shotTool = "直线"
	shotArrow shotTool = "箭头"
	shotBox   shotTool = "方框"
	shotText  shotTool = "文字"
	shotBlur  shotTool = "模糊"
	shotCover shotTool = "遮盖"
)

// Edits, including crops, stay in the original image's pixel space.
// Undo only moves the history cursor; a crop doesn't rewrite earlier marks.
type shotEdit struct {
	tool     shotTool
	from, to image.Point
	color    ui.Color
	width    float32
	points   []image.Point
	text     string
	blur     *image.RGBA
}

func (m shotEdit) rect() image.Rectangle { return image.Rectangle{Min: m.from, Max: m.to}.Canon() }

type shotDocument struct {
	original *image.RGBA
	history  []shotEdit
	cursor   int
}

func (s *shotDocument) bounds() image.Rectangle {
	for i := s.cursor - 1; i >= 0; i-- {
		if m := s.history[i]; m.tool == shotCrop {
			return m.rect()
		}
	}
	return s.original.Bounds()
}

func (s *shotDocument) commit(m shotEdit) {
	clear(s.history[s.cursor:])
	s.history = append(s.history[:s.cursor], m)
	s.cursor++
}

type shotViewport struct {
	bounds           image.Rectangle
	scale, left, top float32
}

func fitShot(size ui.Rect, r image.Rectangle) shotViewport {
	w, h := float32(r.Dx()), float32(r.Dy())
	scale := min(size.W/w, size.H/h, 1)
	return shotViewport{r, scale, (size.W - w*scale) / 2, (size.H - h*scale) / 2}
}

func (v shotViewport) pixel(x, y float32) (image.Point, bool) {
	if v.scale <= 0 {
		return image.Point{}, false
	}
	x, y = (x-v.left)/v.scale, (y-v.top)/v.scale
	w, h := v.bounds.Dx(), v.bounds.Dy()
	inside := x >= 0 && y >= 0 && x <= float32(w) && y <= float32(h)
	return v.bounds.Min.Add(image.Pt(min(w, max(0, int(x+.5))), min(h, max(0, int(y+.5))))), inside
}

func shotRect(r image.Rectangle) ui.Rect {
	return ui.Rect{X: float32(r.Min.X), Y: float32(r.Min.Y), W: float32(r.Dx()), H: float32(r.Dy())}
}

func (v shotViewport) rect(r image.Rectangle) ui.Rect {
	q := shotRect(r.Sub(v.bounds.Min))
	return ui.Rect{X: v.left + q.X*v.scale, Y: v.top + q.Y*v.scale, W: q.W * v.scale, H: q.H * v.scale}
}

func (v shotViewport) point(p image.Point) [2]float32 {
	delta := p.Sub(v.bounds.Min)
	return [2]float32{v.left + float32(delta.X)*v.scale, v.top + float32(delta.Y)*v.scale}
}

// Each UI renderer owns its own bitmap caches; an offscreen render may run
// on a worker while the preview continues drawing or the window resizes.
type shotBitmaps struct {
	original *ui.Bitmap
	blur     map[*image.RGBA]*ui.Bitmap
}

func (b *shotBitmaps) apply(m shotEdit) {
	if m.blur == nil {
		return
	}
	if b.blur == nil {
		b.blur = map[*image.RGBA]*ui.Bitmap{}
	}
	b.blur[m.blur] = ui.NewBitmap(m.blur)
}

func (s *shotDocument) bitmaps() shotBitmaps {
	b := shotBitmaps{original: ui.NewBitmap(s.original)}
	for _, m := range s.history[:s.cursor] {
		b.apply(m)
	}
	return b
}

func (s *shotDocument) draw(p *ui.Painter, v shotViewport, draft *shotEdit, bitmaps shotBitmaps) {
	frame := v.rect(v.bounds)
	p.Clip(frame, 0, func() {
		p.ImageRegion(bitmaps.original, shotRect(v.bounds.Sub(s.original.Bounds().Min)), frame, ui.ImageOptions{})
		for _, m := range s.history[:s.cursor] {
			m.draw(p, v, bitmaps.blur[m.blur])
		}
		if draft == nil {
			return
		}
		switch draft.tool {
		case shotCrop, shotBlur:
			r := draft.rect()
			shade := ui.Color{A: 107}
			if draft.tool == shotCrop {
				// Four non-overlapping strips leave the retained rectangle clear.
				b := v.bounds
				for _, strip := range []image.Rectangle{image.Rect(b.Min.X, b.Min.Y, b.Max.X, r.Min.Y), image.Rect(b.Min.X, r.Max.Y, b.Max.X, b.Max.Y), image.Rect(b.Min.X, r.Min.Y, r.Min.X, r.Max.Y), image.Rect(r.Max.X, r.Min.Y, b.Max.X, r.Max.Y)} {
					if !strip.Empty() {
						p.Fill(v.rect(strip), shade, 0)
					}
				}
			} else {
				p.Fill(v.rect(r), shade, 0)
			}
			p.Stroke(v.rect(r), ui.RGB(0, 0, 0), 0, 3)
			p.Stroke(v.rect(r), ui.RGB(255, 255, 255), 0, 1)
		default:
			draft.draw(p, v, nil)
		}
	})
}

func (m shotEdit) font(scale float32) ui.Font { return ui.Font{Size: m.width * scale, Weight: 600} }

func (m shotEdit) draw(p *ui.Painter, v shotViewport, blur *ui.Bitmap) {
	width := m.width * v.scale
	from, to := v.point(m.from), v.point(m.to)
	switch m.tool {
	case shotPen:
		points := make([][2]float32, 1, 1+len(m.points))
		points[0] = from
		for _, pt := range m.points {
			points = append(points, v.point(pt))
		}
		p.StrokePolyline(points, width, m.color)
	case shotLine, shotArrow:
		p.StrokePolyline([][2]float32{from, to}, width, m.color)
		if m.tool == shotArrow && m.to != m.from {
			dx, dy := to[0]-from[0], to[1]-from[1]
			ratio := min(.5, 4*width/float32(math.Hypot(float64(dx), float64(dy))))
			dx, dy = dx*ratio, dy*ratio
			p.StrokePolyline([][2]float32{{to[0] - dx + dy*.55, to[1] - dy - dx*.55}, to, {to[0] - dx - dy*.55, to[1] - dy + dx*.55}}, width, m.color)
		}
	case shotBox:
		p.Stroke(v.rect(m.rect()), m.color, 0, width)
	case shotText:
		p.TextLayout(ui.ShapeText(m.text, m.font(v.scale), 0), from[0], from[1], m.color)
	case shotCover:
		p.Fill(v.rect(m.rect()), ui.RGB(0, 0, 0), 0)
	case shotBlur:
		p.ImageRegion(blur, ui.Rect{}, v.rect(m.rect()), ui.ImageOptions{})
	}
}
