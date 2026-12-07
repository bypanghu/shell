package workspace

import (
	"fmt"
	"image"
	"image/color"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// One pointer per canvas host; the composited pixels themselves belong to
// the shared document and can be reused on any host.
type shotPixelPointer struct {
	x, y float32
	over bool
}

type shotPixelHUD struct {
	pixelPosition      func(image.Point) image.Point                       // source image pixel to display pixel
	pixelAt            func(x, y float32) (image.Point, color.NRGBA, bool) // frozen display pixel outside the edit
	copyPixelText      func(string) error
	invalidatePixelHUD func()
	pixelCache         shotPixelCache
}

const shotPixelTileSize = 32

type shotPixelTile struct {
	region image.Rectangle
	pixels image.Image
}

type shotPixelCache struct {
	original *image.RGBA
	bounds   image.Rectangle
	layers   **shotEdit // address of first entry in the immutable revision slice
	tiles    [8]shotPixelTile
	next     int
}

// Pixel coordinates identify a cell, not a drawing vertex. The right and
// bottom edges are exclusive, and a fractional coordinate stays in its cell.
func (v shotViewport) samplePixel(x, y float32) (image.Point, bool) {
	if v.bounds.Empty() || !(v.scale > 0) {
		return image.Point{}, false
	}
	x, y = (x-v.left)/v.scale, (y-v.top)/v.scale
	if !(x >= 0 && x < float32(v.bounds.Dx()) && y >= 0 && y < float32(v.bounds.Dy())) {
		return image.Point{}, false
	}
	return v.bounds.Min.Add(image.Pt(int(x), int(y))), true
}

func (e *shotEditor) compositedPixel(pt image.Point) color.NRGBA {
	s := &e.doc
	r := s.current()
	// Most hover traffic is over an untouched screenshot (including after a crop).
	if len(r.layers) == 0 {
		return color.NRGBAModel.Convert(s.original.RGBAAt(pt.X, pt.Y)).(color.NRGBA)
	}
	cache := &e.pixelCache
	if cache.original != s.original || cache.bounds != r.bounds || cache.layers != &r.layers[0] {
		*cache = shotPixelCache{original: s.original, bounds: r.bounds, layers: &r.layers[0]}
	}
	for _, entry := range cache.tiles {
		if pt.In(entry.region) {
			return entry.at(pt)
		}
	}

	// Rasterise just this tile, in output pixel space with the same painter as
	// export. Selection handles, crop masks and in-flight edits are UI only.
	n := shotPixelTileSize
	delta := pt.Sub(r.bounds.Min)
	origin := r.bounds.Min.Add(image.Pt(delta.X/n*n, delta.Y/n*n))
	region := (image.Rectangle{Min: origin, Max: origin.Add(image.Pt(n, n))}).Intersect(r.bounds)
	entry := shotPixelTile{region, s.renderLayers(region, r.layers, e.bitmaps)}
	cache.tiles[cache.next] = entry
	cache.next = (cache.next + 1) % len(cache.tiles)
	return entry.at(pt)
}

func (t shotPixelTile) at(pt image.Point) color.NRGBA {
	// Rendered tiles start at zero; SubImage retains source coordinates.
	at := pt.Sub(t.region.Min).Add(t.pixels.Bounds().Min)
	return color.NRGBAModel.Convert(t.pixels.At(at.X, at.Y)).(color.NRGBA)
}

func (e *shotEditor) trackPixelPointer(pointer *shotPixelPointer, ev ui.InputEvent) {
	switch ev.Kind {
	case ui.InputPointerMove, ui.InputPointerDown, ui.InputPointerUp:
		pointer.x, pointer.y = ev.X, ev.Y
		pointer.over = ev.X >= 0 && ev.Y >= 0 && ev.X < e.size.W && ev.Y < e.size.H
	}
}

func (e *shotEditor) syncPixelPointer(pointer *shotPixelPointer, canvas ui.Element) {
	// MyGo coalesces PointerPosition's movement requests into window frames.
	// Hovered also clears a tracked position when another element covers the
	// canvas, or the pointer leaves without the canvas receiving a move.
	pointer.x, pointer.y, pointer.over = canvas.PointerPosition()
	pointer.over = pointer.over && canvas.Hovered()
}

func (e *shotEditor) hoveredPixel(pointer *shotPixelPointer) (image.Point, color.NRGBA, bool) {
	if !pointer.over || e.busy || e.typing || e.discarding || e.choosingColor {
		return image.Point{}, color.NRGBA{}, false
	}
	if pt, ok := e.viewport().samplePixel(pointer.x, pointer.y); ok {
		position := pt.Sub(e.doc.original.Bounds().Min)
		if e.pixelPosition != nil {
			position = e.pixelPosition(pt)
		}
		return position, e.compositedPixel(pt), true
	}
	if e.pixelAt != nil {
		return e.pixelAt(pointer.x, pointer.y)
	}
	return image.Point{}, color.NRGBA{}, false
}

func (e *shotEditor) copyHoveredHEX(pointer *shotPixelPointer) {
	_, rgb, ok := e.hoveredPixel(pointer)
	if !ok {
		return
	}
	copyText := e.copyPixelText
	if copyText == nil {
		if e.win == nil || e.win.IsDestroyed() {
			return
		}
		copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }
	}
	hex := screenshotPixelHex(rgb)
	if err := copyText(hex); err != nil {
		e.status = "无法复制色号：" + err.Error()
	} else {
		e.status = "已复制色号 " + hex
	}
	if e.invalidatePixelHUD != nil {
		e.invalidatePixelHUD()
	}
}

func (e *shotEditor) drawPixelHUD(p *ui.Painter, r ui.Rect, theme *ui.Theme, pointer *shotPixelPointer) {
	position, rgb, ok := e.hoveredPixel(pointer)
	if !ok {
		return
	}
	hex := screenshotPixelHex(rgb)
	text := fmt.Sprintf("(%d, %d)  %s  ·  H 复制", position.X, position.Y, hex)
	if e.status == "已复制色号 "+hex {
		text = fmt.Sprintf("(%d, %d)  %s  ·  已复制", position.X, position.Y, hex)
	}
	layout := ui.ShapeText(text, ui.Font{Family: theme.Font, Size: 12, Weight: 500, Features: "tnum"}, 0)
	textW, textH := layout.Size()
	const offset, margin, padding, chip, gap float32 = 14, 8, 7, 10, 6
	w, h := textW+2*padding+chip+gap, max(textH, chip)+2*padding
	if r.W < w+2*margin || r.H < h+2*margin {
		return
	}
	x := r.X + pointer.x + offset
	if x+w+margin > r.X+r.W {
		x = r.X + pointer.x - w - offset
	}
	x = max(r.X+margin, min(r.X+r.W-margin-w, x))
	y := r.Y + pointer.y - h - offset
	if y < r.Y+margin {
		y = r.Y + pointer.y + offset
	}
	y = max(r.Y+margin, min(r.Y+r.H-margin-h, y))
	bg, fg := theme.Inverse, theme.InverseText
	if bg.A == 0 {
		bg = theme.Text
	}
	if fg.A == 0 {
		fg = theme.Background
	}
	p.Fill(ui.Rect{X: x, Y: y, W: w, H: h}, bg, theme.Radius)
	swatch := ui.Rect{X: x + padding, Y: y + (h-chip)/2, W: chip, H: chip}
	p.Fill(swatch, ui.RGB(rgb.R, rgb.G, rgb.B), 2)
	p.Stroke(swatch, ui.Color{R: fg.R, G: fg.G, B: fg.B, A: 96}, 2, 1)
	p.TextLayout(layout, x+padding+chip+gap, y+(h-textH)/2, fg)
}
