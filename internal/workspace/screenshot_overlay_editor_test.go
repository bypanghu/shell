package workspace

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/egoist/mygo"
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

// 置顶 hands the final crop and annotations to the desktop at the very
// rectangle the frozen panels showed, in global MyGo points. It is a
// destination of its own: nothing is copied, saved or PNG-encoded, and the
// raster keeps its Retina pixels.
func TestScreenshotPinInPlace(t *testing.T) {
	base := color.RGBA{R: 185, G: 64, B: 95, A: 255}
	img := image.NewRGBA(image.Rect(0, 0, 400, 240)) // 2× pixels of a 200×120 pt selection
	draw.Draw(img, img.Bounds(), image.NewUniform(base), image.Point{}, draw.Src)
	e := newShotEditor(img)
	// Displays left of and below the primary one: MyGo frames may start negative.
	// The selection straddles them at global (-100, 260).
	left := &shotEditSurface{host: &shotOverlayHost{Controls: true, Frame: mygo.Rectangle{X: -400, Y: 100, Width: 400, Height: 800}, Selection: ui.Rect{X: 300, Y: 160, W: 200, H: 120}}}
	right := &shotEditSurface{host: &shotOverlayHost{Frame: mygo.Rectangle{Y: 100, Width: 400, Height: 800}, Selection: ui.Rect{X: -100, Y: 160, W: 200, H: 120}}}
	main := ui.NewTester(func(c *ui.Context) { e.overlayView(c, left) }, 800, 400)
	aux := ui.NewTester(func(c *ui.Context) { e.overlayView(c, right) }, 400, 400)
	var events []string
	exports := 0
	e.deliver = func([]byte, bool) (bool, error) { exports++; return true, nil }
	var pinned []*image.RGBA
	var bounds []mygo.Rectangle
	e.pin = func(i *image.RGBA, r mygo.Rectangle) {
		events = append(events, "pin")
		pinned, bounds = append(pinned, i), append(bounds, r)
	}
	closed := false
	e.closeWindow = func() { closed = true; events = append(events, "close") }

	// Crop to 160×120 px, 20×10 pt into the selection. Without annotations
	// the raster is a view into the capture, which the pin must still own.
	crop := image.Rect(40, 20, 200, 140)
	e.commit(shotEdit{tool: shotCrop, from: crop.Min, to: crop.Max})
	want := mygo.Rectangle{X: -80, Y: 270, Width: 80, Height: 60}
	for _, s := range []*shotEditSurface{right, left} {
		e.bindSurface(s)
		if got := s.host.screenRect(e.viewport().rect(e.doc.bounds())); got != want {
			t.Fatalf("crop on screen from host %+v: %v, want %v", s.host.Frame, got, want)
		}
	}
	main.Frame() // lay out the cropped selection and enable its pin destination
	if err := main.Click("置顶"); err != nil {
		t.Fatal(err)
	}
	if !closed || e.busy || exports != 0 {
		t.Fatalf("pin: closed=%v busy=%v exports=%d", closed, e.busy, exports)
	}
	if len(pinned) != 1 || bounds[0] != want {
		t.Fatalf("pinned %d times at %v, want once at %v", len(pinned), bounds, want)
	}
	if r := pinned[0].Bounds(); r != image.Rect(0, 0, 160, 120) || pinned[0].Stride != 160*4 {
		t.Fatalf("pin raster bounds=%v stride=%d, want a compact 160×120", r, pinned[0].Stride)
	}
	if got := pinned[0].RGBAAt(5, 5); got != base {
		t.Fatalf("pin pixel = %v, want %v", got, base)
	}

	closed = false
	e.commit(shotEdit{tool: shotCover, from: image.Pt(60, 40), to: image.Pt(100, 80)})
	main.Key(0, ui.KeyP)
	if !closed || len(pinned) != 2 || bounds[1] != want {
		t.Fatalf("P shortcut: closed=%v pins=%d bounds=%v", closed, len(pinned), bounds)
	}
	if got := pinned[1].Bounds(); got != image.Rect(0, 0, 160, 120) {
		t.Fatalf("annotated pin raster bounds = %v, want zero-based 160×120", got)
	}
	if got := pinned[1].RGBAAt(40, 40); got != (color.RGBA{A: 255}) {
		t.Fatalf("cover missing from pin: %v", got)
	}
	// Pin first, then close: the desktop must never show through in between.
	if len(events) != 4 || events[0] != "pin" || events[1] != "close" || events[2] != "pin" || events[3] != "close" {
		t.Fatalf("pin/close order: %v", events)
	}
	if img.RGBAAt(0, 0) != base || e.doc.bounds() != crop || e.doc.cursor != 2 {
		t.Fatal("pin changed the captured pixels, the crop or the history")
	}
	if _, ok := aux.Find("置顶"); ok {
		t.Fatal("pin action on auxiliary display")
	}
}
