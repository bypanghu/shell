package workspace

import (
	"errors"
	"image"
	"image/color"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func TestScreenshotRegionPixelHUD(t *testing.T) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_LOCAL); err != nil {
		t.Fatal(err)
	}
	defer regionAutoreleasePool()()
	q, err := loadRegionQuartz()
	if err != nil {
		t.Fatal(err)
	}
	red, blue := color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}
	first := cacheRegionPixels(q, regionTestImage(t, 4, []color.RGBA{red, red, blue, blue}), 4, 4)
	if first == nil || first.Bounds() != image.Rect(0, 0, 4, 4) {
		t.Fatalf("first frozen raster: %v", first)
	}
	second := image.NewRGBA(image.Rect(0, 0, 2, 2))
	second.SetRGBA(0, 0, color.RGBA{R: 1, G: 10, B: 200, A: 255})

	var hud regionPixelHUD
	defer hud.clearPixel()
	// The synthetic screens meet at x=0, have different pixel densities,
	// and the first display has a negative global origin.
	layer := func() objc.ID { return regionClass("CALayer").Send(objc.RegisterName("layer")) }
	hud.addPixelOverlay(layer(), regionRect{regionPoint{-240, -50}, regionSize{240, 200}}, 2, first)
	hud.addPixelOverlay(layer(), regionRect{regionPoint{0, -50}, regionSize{240, 200}}, 1, second)
	for _, tc := range []struct {
		mouse regionPoint
		point image.Point
		hex   string
	}{
		{regionPoint{-240, 150}, image.Pt(0, 0), "#FF0000"},
		{regionPoint{-1, -49}, image.Pt(3, 3), "#0000FF"},
		{regionPoint{0, 149}, image.Pt(0, 0), "#010AC8"},
	} {
		hud.updatePixel(tc.mouse)
		if hud.pixelOverlay == nil || hud.pixelSample.point != tc.point || screenshotPixelHex(hud.pixelSample.rgb) != tc.hex {
			t.Fatalf("hover %v: sample=%+v, want %v %s", tc.mouse, hud.pixelSample, tc.point, tc.hex)
		}
		if got := regionPixelLayerText(hud.pixelOverlay.value); got != tc.hex {
			t.Errorf("hover %v: displayed %q, want %q", tc.mouse, got, tc.hex)
		}
	}
	if !objc.Send[bool](hud.pixelOverlays[0].panel, objc.RegisterName("isHidden")) {
		t.Error("previous display HUD is still visible")
	}
	var written []string
	copyHex := func(s string) error { written = append(written, s); return nil }
	if !hud.copyHoveredPixel(regionPoint{-1, -49}, copyHex) || len(written) != 1 || written[0] != "#0000FF" {
		t.Fatalf("copy did not refresh the hovered display: %v", written)
	}
	if got := regionPixelLayerText(hud.pixelOverlay.hint); got != "已复制 #0000FF" {
		t.Errorf("copy feedback: %q", got)
	}
	if !hud.copyHoveredPixel(regionPoint{0, 150}, func(string) error { return errors.New("clipboard unavailable") }) || hud.pixelFeedback != "无法复制" {
		t.Errorf("clipboard failure feedback: %q", hud.pixelFeedback)
	}
	if hud.copyHoveredPixel(regionPoint{240, 150}, copyHex) || hud.pixelOverlay != nil || len(written) != 1 {
		t.Errorf("outside copy reused a stale sample: %v", written)
	}
}

func regionPixelLayerText(layer objc.ID) string {
	return objc.Send[string](layer.Send(objc.RegisterName("string")), objc.RegisterName("UTF8String"))
}
