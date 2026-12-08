package workspace

import (
	"image"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type testPinWindow struct {
	bounds mygo.Rectangle
	closed bool
}

func (w *testPinWindow) Bounds() mygo.Rectangle     { return w.bounds }
func (w *testPinWindow) SetBounds(r mygo.Rectangle) { w.bounds = r }
func (w *testPinWindow) Close()                     { w.closed = true }

func TestScreenshotPinnedImage(t *testing.T) {
	win := &testPinWindow{bounds: mygo.Rectangle{X: -500, Y: 50, Width: 240, Height: 120}}
	pixels := image.NewRGBA(image.Rect(0, 0, 480, 240))
	for i := range pixels.Pix {
		pixels.Pix[i] = 255
	}
	p := &screenshotPin{bitmap: ui.NewBitmap(pixels), opacity: 100, scale: 1, original: image.Pt(240, 120), window: win}
	app := ui.NewTester(p.view, 240, 120)
	app.Move(30, 70)
	app.Scroll(40, 80, 0, 500)
	if want := (mygo.Rectangle{X: -470, Y: 110, Width: 60, Height: 30}); win.bounds != want {
		t.Fatalf("wheel zoom out: got %+v, want %+v", win.bounds, want)
	}
	app.Scroll(10, 20, 0, -1000)
	if want := (mygo.Rectangle{X: -620, Y: -190, Width: 960, Height: 480}); win.bounds != want || p.opacity != 100 {
		t.Fatalf("wheel zoom in: got %+v, want %+v at full opacity (got %v%%)", win.bounds, want, p.opacity)
	}
	track, ok := app.Find("截图不透明度")
	if !ok {
		t.Fatal("slider vanished over image")
	}
	app.ClickAt(track.X+track.W/2, track.Y+track.H/2)
	if p.opacity <= minPinOpacity || p.opacity >= 100 {
		t.Fatalf("slider did not change opacity: %.1f", p.opacity)
	}
	app.Frame()
	if got, want := int(app.Image().RGBAAt(20, 80).A), int(p.opacity*255/100); got < want-2 || got > want+2 {
		t.Fatalf("image should reveal desktop: alpha=%d, want about %d", got, want)
	}
	button, ok := app.Find("关闭贴图")
	if !ok || button.X+button.W > 24 || button.Y+button.H > 24 {
		t.Fatalf("no close control in upper left: %+v", button)
	}
	app.ClickAt(button.X+button.W/2, button.Y+button.H/2)
	if !win.closed {
		t.Fatal("close control did not dismiss pin")
	}
	win.closed = false
	app.Move(-5, -5)
	if _, ok := app.Find("截图不透明度"); ok {
		t.Fatal("controls visible outside pinned image")
	}
	app.Key(0, ui.KeyEscape)
	if !win.closed {
		t.Fatal("Escape should dismiss pin")
	}
}
