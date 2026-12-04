package workspace

import (
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Exercise both preview-only overlays without sampling the user's desktop.
func TestScreenshotMaskAndColorPicker(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 200, 120))
	ink := color.RGBA{R: 214, G: 30, B: 52, A: 255}
	draw.Draw(img, img.Bounds(), image.NewUniform(ink), image.Point{}, draw.Src)
	e := newShotEditor(img)
	app := ui.NewTester(e.view, 720, 520)
	click := func(label string) {
		t.Helper()
		if err := app.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("裁切")
	r, ok := app.Find("截图画布")
	if !ok {
		t.Fatal("missing canvas")
	}
	cx, cy := int(r.X+r.W/2), int(r.Y+r.H/2)
	app.Press(float32(cx+60), float32(cy+30))
	app.Move(float32(cx-60), float32(cy-30))
	frame := app.Image()
	pixel := func(x, y int) color.RGBA { return color.RGBAModel.Convert(frame.At(x, y)).(color.RGBA) }
	if got := pixel(cx, cy); got != ink {
		t.Fatalf("crop interior tinted: %v", got)
	}
	// Neutral 96 at 10% over (214, 30, 52), allowing renderer rounding.
	if got := pixel(cx-80, cy); got.R < 201 || got.R > 204 || got.G < 35 || got.G > 38 {
		t.Fatalf("unexpected mask color: %v", got)
	}
	app.Release(float32(cx-60), float32(cy-30))
	click("箭头")
	app.Key(0, ui.KeyH)
	app.Advance(time.Second)
	click("从图取色")
	app.ClickAt(float32(cx), float32(cy))
	app.Advance(time.Second)
	if e.pendingColor != ui.RGB(ink.R, ink.G, ink.B) || e.pendingColor == e.ink {
		t.Fatalf("pixel sample should be staged: %v, ink %v", e.pendingColor, e.ink)
	}
	app.Key(0, ui.KeyEscape)
	if e.choosingColor || e.ink == e.pendingColor {
		t.Fatal("cancel committed color")
	}
	app.Key(0, ui.KeyH)
	app.Advance(time.Second)
	click("从图取色")
	app.ClickAt(float32(cx), float32(cy))
	app.Advance(time.Second)
	click("应用色号")
	if e.choosingColor || e.ink != ui.RGB(ink.R, ink.G, ink.B) {
		t.Fatalf("could not apply sampled color: %v", e.ink)
	}
	app.Key(0, ui.KeyH)
	app.Advance(time.Second)
	click("Hex")
	app.Key(ui.Cmd, ui.KeyA)
	app.Type("#237bac")
	click("应用色号")
	if got := e.ink; got != ui.Hex("#237bac") {
		t.Fatalf("custom HEX was not applied: %v", got)
	}
}
