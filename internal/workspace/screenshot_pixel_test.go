package workspace

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestScreenshotPixelCoordinates(t *testing.T) {
	v := shotViewport{bounds: image.Rect(12, 20, 42, 40), scale: .5, left: 8, top: 6}
	for _, tt := range []struct {
		x, y float32
		pt   image.Point
		ok   bool
	}{
		{8, 6, image.Pt(12, 20), true},
		{8.49, 6.49, image.Pt(12, 20), true},
		{8.5, 6.5, image.Pt(13, 21), true},
		{22.99, 15.99, image.Pt(41, 39), true},
		{23, 15.99, image.Point{}, false},
		{22.99, 16, image.Point{}, false},
		{7.99, 6, image.Point{}, false},
	} {
		if pt, ok := v.samplePixel(tt.x, tt.y); pt != tt.pt || ok != tt.ok {
			t.Errorf("pixel at (%v, %v) = (%v, %v), want (%v, %v)", tt.x, tt.y, pt, ok, tt.pt, tt.ok)
		}
	}
}

func TestScreenshotHoverCopiesCompositedHEX(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 120))
	ink := color.NRGBA{R: 0x11, G: 0x7A, B: 0x9C, A: 255}
	draw.Draw(img, img.Bounds(), image.NewUniform(ink), image.Point{}, draw.Src)
	e := newShotEditor(img)
	cover := shotEdit{tool: shotCover, from: image.Pt(72, 40), to: image.Pt(110, 74)}
	e.commit(cover)
	e.commit(shotEdit{tool: shotCrop, from: image.Pt(16, 12), to: image.Pt(173, 107)})
	e.selectTool(shotSelect)
	var copied []string
	e.copyPixelText = func(s string) error {
		copied = append(copied, s)
		return nil
	}
	app := ui.NewTester(e.view, 720, 520)
	click := func(label string) {
		t.Helper()
		if err := app.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	point := func(x, y int) (float32, float32) {
		v := e.viewport()
		xy := v.point(image.Pt(x, y))
		return e.canvasOrigin.X + xy[0] + v.scale/4, e.canvasOrigin.Y + xy[1] + v.scale/4
	}
	copyHEX := func(want string) {
		t.Helper()
		before := len(copied)
		app.Key(0, ui.KeyH)
		if want == "" {
			if len(copied) != before {
				t.Fatalf("unexpected clipboard change: %v", copied[before:])
			}
			return
		}
		if len(copied) != before+1 || copied[before] != want {
			t.Fatalf("copied %v, want %s", copied[before:], want)
		}
	}

	// Selection furniture isn't part of the sampled document; H never opens
	// the annotation palette, changes the selected object or adds history.
	app.ClickAt(point(90, 55))
	if e.selected == 0 {
		t.Fatal("cover was not selected")
	}
	selected, cursor, drawingInk := e.selected, e.doc.cursor, e.ink
	copyHEX("#000000")
	app.Move(point(64, 42))
	copyHEX("#117A9C")
	if e.selected != selected || e.doc.cursor != cursor || e.ink != drawingInk || e.choosingColor {
		t.Fatal("H changed editor state beyond clipboard and feedback")
	}

	// Leaving the canvas and pressing H must not copy a stale sample.
	app.Move(5, 5)
	copyHEX("")
	app.Press(point(90, 55))
	app.Move(point(135, 55))
	copyHEX("#117A9C") // while moving, H copies the committed pixel shown by the HUD
	app.Release(point(135, 55))
	copyHEX("#000000")
	app.Move(point(90, 55))
	copyHEX("#117A9C")
	app.Key(ui.Cmd, ui.KeyZ)
	copyHEX("#000000") // same pointer, different revision

	// The palette still samples on click; H doesn't change its pending color
	// or switch modes. A visible picker blocks the global H action.
	click("箭头")
	click("色号")
	app.Advance(time.Second)
	app.Move(point(90, 55))
	copyHEX("")
	click("从图取色")
	app.Move(point(90, 55))
	pending := e.pendingColor
	copyHEX("#000000")
	if !e.samplingColor || e.pendingColor != pending {
		t.Fatal("H ended or changed palette sampling")
	}
	app.ClickAt(point(90, 55))
	app.Advance(time.Second)
	if !e.choosingColor || e.pendingColor != ui.RGB(0, 0, 0) {
		t.Fatal("palette did not stage the composited color")
	}
	copyHEX("")
	app.Key(0, ui.KeyEscape)
	app.Advance(time.Second)

	click("文字")
	app.ClickAt(point(90, 55))
	app.Advance(time.Second)
	if !e.typing {
		t.Fatal("text editor did not open")
	}
	copyHEX("")
	app.Type("h")
	if e.textValue != "h" {
		t.Fatalf("text dialog lost typed h: %q", e.textValue)
	}
	var closed bool
	e.closeWindow = func() { closed = true }
	app.Key(0, ui.KeyEscape)
	app.Advance(time.Second)
	app.Move(point(90, 55))
	app.Key(0, ui.KeyEscape)
	app.Advance(time.Second)
	if !closed {
		t.Fatal("Esc did not close editor")
	}
}

func TestScreenshotPixelDisplayMapping(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 16, 12))
	img.SetRGBA(6, 5, color.RGBA{R: 21, G: 43, B: 15, A: 255})
	e := newShotEditor(img)
	e.size = ui.Rect{W: 80, H: 60}
	e.commit(shotEdit{tool: shotCrop, from: image.Pt(4, 4), to: image.Pt(12, 9)})
	e.pixelPosition = func(pt image.Point) image.Point { return pt.Add(image.Pt(120, 200)) }
	e.pixelAt = func(x, y float32) (image.Point, color.NRGBA, bool) {
		return image.Pt(int(x)*2, int(y)*2), color.NRGBA{B: 255, A: 255}, true
	}
	xy := e.viewport().point(image.Pt(6, 5))
	pt, rgb, ok := e.hoveredPixel(&shotPixelPointer{x: xy[0] + .25, y: xy[1] + .25, over: true})
	if !ok || pt != image.Pt(126, 205) || rgb != (color.NRGBA{R: 21, G: 43, B: 15, A: 255}) {
		t.Fatalf("edited pixel = %v, %v, %v", pt, rgb, ok)
	}
	pt, rgb, ok = e.hoveredPixel(&shotPixelPointer{x: 3, y: 7, over: true})
	if !ok || pt != image.Pt(6, 14) || rgb != (color.NRGBA{B: 255, A: 255}) {
		t.Fatalf("frozen display pixel = %v, %v, %v", pt, rgb, ok)
	}
	if _, _, ok := e.hoveredPixel(&shotPixelPointer{x: 3, y: 7}); ok {
		t.Fatal("sampled display for a pointer outside the canvas")
	}
}
