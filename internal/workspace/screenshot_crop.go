package workspace

import (
	"image"

	"github.com/egoist/mygo/ui"
)

// Shared by the native region picker and the editor's black crop mask.
const screenshotMaskOpacity = 0.30

// The mask is view chrome, never part of shotDocument.render. Painting
// disjoint strips leaves the selected pixels completely untouched.
func (e *shotEditor) drawCropMask(p *ui.Painter, v shotViewport) {
	if e.tool != shotCrop {
		return
	}
	b := v.bounds
	// After release the canvas already consists of the retained region.
	// Keep it in full color until the next crop gesture starts.
	if e.draft == nil && b != e.doc.original.Bounds() {
		return
	}
	var keep image.Rectangle
	if e.draft != nil && e.draft.tool == shotCrop {
		keep = e.draft.rect().Intersect(b)
	}
	paintShotShade(p, v, b, keep)
}

func paintShotShade(p *ui.Painter, v shotViewport, b, keep image.Rectangle) {
	shade := ui.RGBA(0, 0, 0, screenshotMaskOpacity)
	if keep.Empty() {
		p.Fill(v.rect(b), shade, 0)
		return
	}
	for _, r := range [...]image.Rectangle{
		image.Rect(b.Min.X, b.Min.Y, b.Max.X, keep.Min.Y),
		image.Rect(b.Min.X, keep.Max.Y, b.Max.X, b.Max.Y),
		image.Rect(b.Min.X, keep.Min.Y, keep.Min.X, keep.Max.Y),
		image.Rect(keep.Max.X, keep.Min.Y, b.Max.X, keep.Max.Y),
	} {
		if !r.Empty() {
			p.Fill(v.rect(r), shade, 0)
		}
	}
}
