package workspace

import (
	"image"
	"image/draw"
	"slices"

	"github.com/egoist/mygo/ui"
)

type shotBlurPatch struct {
	region image.Rectangle // original pixel coordinates, clipped to the active crop
	pixels *image.RGBA
}

// Blur samples the composed layers below it. Reuse only patches whose own
// input rectangle, preceding annotations and any preceding patches agree.
func (s *shotDocument) updateBlurs(previous shotDocument) {
	old, next := previous.current(), s.current()
	firstChanged := 0
	for firstChanged < min(len(old.layers), len(next.layers)) && old.layers[firstChanged] == next.layers[firstChanged] {
		firstChanged++
	}
	s.blurs = nil
	var bitmap shotBitmaps // worker-local; preview can keep painting on main
	for i, m := range next.layers {
		if m.tool != shotBlur {
			continue
		}
		region := m.rect().Intersect(next.bounds)
		if region.Empty() {
			continue
		}
		patch := previous.blurs[m.id]
		if i >= firstChanged || patch.region != region {
			if bitmap.original == nil {
				bitmap.original = ui.NewBitmap(s.original)
				bitmap.updateBlurs(s.blurs)
			}
			pixels := blurShot(s.renderLayers(region, next.layers[:i], bitmap), max(6, int(m.width*3)))
			// No later blur may lighten a solid redaction. Restore every
			// covered pixel in this patch after filtering its neighborhood.
			for _, below := range next.layers[:i] {
				if below.tool == shotCover {
					covered := below.rect().Intersect(region).Sub(region.Min)
					draw.Draw(pixels, covered, image.Black, image.Point{}, draw.Src)
				}
			}
			patch = shotBlurPatch{region: region, pixels: pixels}
			// Subsequent layers sample the updated patch even if their own
			// geometry did not change.
			firstChanged = min(i, firstChanged)
		}
		if s.blurs == nil {
			s.blurs = make(map[int]shotBlurPatch)
		}
		s.blurs[m.id] = patch
		if bitmap.original != nil {
			if bitmap.blur == nil {
				bitmap.blur = make(map[int]shotBlurBitmap)
			}
			bitmap.blur[m.id] = shotBlurBitmap{patch: patch, bitmap: ui.NewBitmap(patch.pixels)}
		}
	}
}

func (e *shotEditor) showRevision(next shotDocument, newEdit bool) {
	if next.cursor == e.doc.cursor {
		return
	}
	previous := e.doc
	install := func() {
		if newEdit && e.exported >= next.cursor {
			e.exported = -1
		}
		e.doc = next
		e.bitmaps.updateBlurs(next.blurs)
		e.finish("", nil)
	}
	revision := next.current()
	if !slices.ContainsFunc(revision.layers, func(m *shotEdit) bool {
		return m.tool == shotBlur && !m.rect().Intersect(revision.bounds).Empty()
	}) {
		next.blurs = nil
		install()
		return
	}
	e.busy = true
	e.status = "正在更新模糊区域…"
	e.job(func() func() {
		next.updateBlurs(previous)
		return install
	})
}

// Two separable box passes approximate a Gaussian. Average only pixels
// inside the selection, so cropped-out content cannot bleed back in.
func blurShot(src image.Image, radius int) *image.RGBA {
	r := image.Rectangle{Max: src.Bounds().Size()}
	a, b := image.NewRGBA(r), image.NewRGBA(r)
	draw.Draw(a, r, src, src.Bounds().Min, draw.Src)
	for range 2 {
		for y := 0; y < r.Dy(); y++ {
			blurStrip(a.Pix[y*a.Stride:], b.Pix[y*b.Stride:], 4, r.Dx(), radius)
		}
		for x := 0; x < r.Dx(); x++ {
			blurStrip(b.Pix[4*x:], a.Pix[4*x:], a.Stride, r.Dy(), radius)
		}
	}
	return a
}

func blurStrip(src, dst []byte, stride, n, radius int) {
	var sum [4]int
	left, right := 0, 0
	for i := 0; i < n; i++ {
		for right < min(n, i+radius+1) {
			for k := range sum {
				sum[k] += int(src[right*stride+k])
			}
			right++
		}
		if left < i-radius {
			for k := range sum {
				sum[k] -= int(src[left*stride+k])
			}
			left++
		}
		for k, v := range sum {
			dst[i*stride+k] = uint8(v / (right - left))
		}
	}
}
