package workspace

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/egoist/mygo/ui"
)

// A retina selection straddles two 400-point displays. Neither cropping nor
// drawing on the second screen may refit or move the shared document.
func TestScreenshotInPlaceAcrossDisplays(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 400, 240))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 185, G: 64, B: 95, A: 255}), image.Point{}, draw.Src)
	e := newShotEditor(img)
	left := &shotEditSurface{host: &shotOverlayHost{Controls: true, Selection: ui.Rect{X: 300, Y: 160, W: 200, H: 120}}}
	right := &shotEditSurface{host: &shotOverlayHost{Selection: ui.Rect{X: -100, Y: 160, W: 200, H: 120}}}
	main := ui.NewTester(func(c *ui.Context) { e.overlayView(c, left) }, 400, 400)
	aux := ui.NewTester(func(c *ui.Context) { e.overlayView(c, right) }, 400, 400)
	if _, ok := main.Find("箭头"); !ok {
		t.Fatal("missing annotation tools on control display")
	}
	if _, ok := aux.Find("箭头"); ok {
		t.Fatal("duplicate tools on auxiliary display")
	}
	aux.Press(20, 190)
	aux.Move(75, 225)
	aux.Release(75, 225)
	layers := e.doc.current().layers
	if len(layers) != 1 || layers[0].from != image.Pt(240, 60) || layers[0].to != image.Pt(350, 130) {
		t.Fatalf("wrong auxiliary display coordinates: %+v", layers)
	}
	e.commit(shotEdit{tool: shotCrop, from: image.Pt(100, 40), to: image.Pt(370, 200)})
	for _, tc := range []struct {
		s *shotEditSurface
		x float32
	}{{left, 350}, {right, -50}} {
		e.bindSurface(tc.s)
		r := e.viewport().rect(e.doc.bounds())
		if r.X != tc.x || r.Y != 180 || r.W != 135 || r.H != 80 {
			t.Fatalf("crop shifted on desktop: %+v", r)
		}
	}
	e.copyPixelText = func(s string) error {
		if s != "#B9405F" {
			t.Fatalf("wrong hover HEX: %q", s)
		}
		e.status = "test-copied"
		return nil
	}
	aux.Move(3, 186)
	main.Key(0, ui.KeyH)
	if e.status != "已复制色号 #B9405F" {
		t.Fatalf("H on key display did not sample hovered display: %q", e.status)
	}
}
