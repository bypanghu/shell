package workspace

import (
	"image"
	"image/draw"

	"cyros.com/shell/internal/config"
	xdraw "golang.org/x/image/draw"
)

// prepareScreenshotPNG works on the final raster (including crop and marks),
// never on the document or preview. At the defaults it returns the original
// raster unchanged, including when it is a view into the captured pixels.
func prepareScreenshotPNG(src image.Image, output config.ScreenshotOutput) image.Image {
	sr := src.Bounds()
	percent := output.ScalePercent
	// Round to the nearest pixel and keep both dimensions nonzero.
	w := max(1, (sr.Dx()*percent+50)/100)
	h := max(1, (sr.Dy()*percent+50)/100)
	radius := min(output.CornerRadius, min(w, h)/2)
	resize := w != sr.Dx() || h != sr.Dy()
	if !resize && radius == 0 {
		return src
	}

	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	if resize {
		// Bounded-memory interpolation, including for large Retina captures.
		xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, sr, draw.Src, nil)
	} else {
		draw.Draw(dst, dst.Bounds(), src, sr.Min, draw.Src)
	}
	roundScreenshotCorners(dst, radius)
	return dst
}

func roundScreenshotCorners(img *image.RGBA, radius int) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	const samples = 4 // per axis, only used by pixels crossing the arc
	const count = samples * samples
	r2 := float64(radius * radius)
	for y := range radius {
		dy := float64(radius - y)
		for x := range radius {
			dx := float64(radius - x)
			if dx*dx+dy*dy <= r2 {
				continue // pixel entirely inside the round rect
			}
			coverage := 0
			if (dx-1)*(dx-1)+(dy-1)*(dy-1) < r2 {
				for sy := range samples {
					b := dy - (float64(sy)+0.5)/samples
					for sx := range samples {
						a := dx - (float64(sx)+0.5)/samples
						if a*a+b*b <= r2 {
							coverage++
						}
					}
				}
			}
			for _, yy := range [2]int{y, h - 1 - y} {
				for _, xx := range [2]int{x, w - 1 - x} {
					i := yy*img.Stride + xx*4
					// RGBA is premultiplied: apply coverage to RGB and A alike.
					for k := i; k < i+4; k++ {
						img.Pix[k] = uint8((int(img.Pix[k])*coverage + count/2) / count)
					}
				}
			}
		}
	}
}
