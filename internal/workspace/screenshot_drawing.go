package workspace

import (
	"image"

	"github.com/egoist/mygo/ui"
)

type shotTool string

const (
	shotSelect shotTool = "选择"
	shotCrop   shotTool = "裁切"
	shotPen    shotTool = "画笔"
	shotLine   shotTool = "直线"
	shotArrow  shotTool = "箭头"
	shotBox    shotTool = "方框"
	shotText   shotTool = "文字"
	shotBlur   shotTool = "模糊"
	shotCover  shotTool = "遮盖"
)

// Annotations stay in the original image's pixel space, including across crops.
type shotEdit struct {
	id       int
	tool     shotTool
	from, to image.Point
	color    ui.Color
	width    float32
	points   []image.Point
	text     string
}

func (m shotEdit) rect() image.Rectangle { return image.Rectangle{Min: m.from, Max: m.to}.Canon() }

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
	blur     map[int]shotBlurBitmap
}

type shotBlurBitmap struct {
	patch  shotBlurPatch
	bitmap *ui.Bitmap
}

func (s *shotDocument) bitmaps() shotBitmaps {
	b := shotBitmaps{original: ui.NewBitmap(s.original)}
	b.updateBlurs(s.blurs)
	return b
}

func (b *shotBitmaps) updateBlurs(blurs map[int]shotBlurPatch) {
	var next map[int]shotBlurBitmap
	if len(blurs) > 0 {
		next = make(map[int]shotBlurBitmap, len(blurs))
	}
	for id, patch := range blurs {
		cached := b.blur[id]
		if cached.patch != patch {
			cached = shotBlurBitmap{patch: patch, bitmap: ui.NewBitmap(patch.pixels)}
		}
		next[id] = cached
	}
	b.blur = next
}

func (s *shotDocument) draw(p *ui.Painter, v shotViewport, draft, moved *shotEdit, bitmaps shotBitmaps) {
	frame := v.rect(v.bounds)
	p.Clip(frame, 0, func() {
		s.drawLayers(p, v, s.current().layers, moved, bitmaps)
		if draft == nil {
			return
		}
		switch draft.tool {
		case shotCrop, shotBlur:
			r := v.rect(draft.rect())
			if draft.tool == shotBlur {
				p.Fill(r, ui.Color{A: 107}, 0)
			}
			p.Stroke(r, ui.RGB(0, 0, 0), 0, 3)
			p.Stroke(r, ui.RGB(255, 255, 255), 0, 1)
		default:
			draft.draw(p, v)
		}
	})
}

func (s *shotDocument) drawLayers(p *ui.Painter, v shotViewport, layers []*shotEdit, moved *shotEdit, bitmaps shotBitmaps) {
	p.ImageRegion(bitmaps.original, shotRect(v.bounds.Sub(s.original.Bounds().Min)), v.rect(v.bounds), ui.ImageOptions{})
	for _, m := range layers {
		if moved != nil && moved.id == m.id {
			m = moved
		}
		if m.tool == shotBlur {
			if blur := bitmaps.blur[m.id]; blur.bitmap != nil {
				p.ImageRegion(blur.bitmap, ui.Rect{}, v.rect(blur.patch.region), ui.ImageOptions{})
			}
		} else {
			m.draw(p, v)
		}
	}
}

func (m shotEdit) font(scale float32) ui.Font { return ui.Font{Size: m.width * scale, Weight: 600} }

func (m shotEdit) draw(p *ui.Painter, v shotViewport) {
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
			left, right := shotArrowHead(from, to, width)
			p.StrokePolyline([][2]float32{left, to, right}, width, m.color)
		}
	case shotBox:
		p.Stroke(v.rect(m.rect()), m.color, 0, width)
	case shotText:
		p.TextLayout(ui.ShapeText(m.text, m.font(v.scale), 0), from[0], from[1], m.color)
	case shotCover:
		p.Fill(v.rect(m.rect()), ui.RGB(0, 0, 0), 0)
	}
}
