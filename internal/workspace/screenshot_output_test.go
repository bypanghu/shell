package workspace

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"

	"cyros.com/shell/internal/config"
)

func TestScreenshotOutputPNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 40, 28))
	base := color.RGBA{40, 120, 200, 255}
	crop := image.Rect(10, 8, 30, 20)
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	draw.Draw(img, crop, image.NewUniform(base), image.Point{}, draw.Src)
	e := newShotEditor(img)
	e.commit(shotEdit{tool: shotCrop, from: crop.Min, to: crop.Max})
	e.commit(shotEdit{tool: shotCover, from: image.Pt(18, 12), to: image.Pt(22, 16)})
	output := config.ScreenshotOutput{ScalePercent: 50, CornerRadius: 32}
	e.outputOptions = func() config.ScreenshotOutput { return output }
	var copied, saved []byte
	e.deliver = func(data []byte, copyImage bool) (bool, error) {
		if copyImage {
			copied = data
		} else {
			saved = data
		}
		return true, nil
	}
	e.export(true)
	e.export(false)
	if len(copied) == 0 || !bytes.Equal(copied, saved) {
		t.Fatal("clipboard and save should receive the same PNG")
	}
	decoded, err := png.Decode(bytes.NewReader(copied))
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Bounds(); got != image.Rect(0, 0, 10, 6) {
		t.Fatalf("scaled crop bounds = %v", got)
	}
	pixel := func(x, y int) color.RGBA { return color.RGBAModel.Convert(decoded.At(x, y)).(color.RGBA) }
	for _, corner := range []image.Point{{0, 0}, {9, 0}, {0, 5}, {9, 5}} {
		if got := pixel(corner.X, corner.Y); got != (color.RGBA{}) {
			t.Errorf("corner %v = %v, want transparent", corner, got)
		}
	}
	if got := pixel(1, 0); got.A == 0 || got.A == 255 || got.R > got.A || got.G > got.A || got.B > got.A {
		t.Errorf("rounded edge = %v, want premultiplied color at intermediate alpha", got)
	}
	if got := pixel(3, 0); got != base {
		t.Errorf("top edge = %v, want unchanged crop color %v", got, base)
	}
	if got := pixel(4, 2); got != (color.RGBA{A: 255}) {
		t.Errorf("scaled cover annotation = %v, want opaque black", got)
	}
	if e.doc.bounds() != crop || e.doc.cursor != 2 || img.RGBAAt(crop.Min.X, crop.Min.Y) != base {
		t.Fatal("export changed the crop, history, or captured pixels")
	}

	// The settings callback is read for each export even on a long-lived editor.
	output = config.DefaultScreenshotOutput()
	e.export(true)
	decoded, err = png.Decode(bytes.NewReader(copied))
	if err != nil {
		t.Fatal(err)
	}
	if got := decoded.Bounds().Size(); got != crop.Size() {
		t.Fatalf("default export = %v, want unchanged %v", got, crop.Size())
	}
	if got := pixel(0, 0); got != base {
		t.Errorf("default corner = %v, want %v", got, base)
	}
}

func TestScreenshotOutputPixels(t *testing.T) {
	// A non-zero source origin models cropped views. An existing transparent
	// edge must not be flattened even if the requested radius clamps to zero.
	src := image.NewRGBA(image.Rect(8, 13, 15, 14))
	for x := src.Bounds().Min.X; x < src.Bounds().Max.X; x++ {
		src.SetRGBA(x, 13, color.RGBA{0, 40, 20, 80})
	}
	if got := prepareScreenshotPNG(src, config.DefaultScreenshotOutput()); got != src {
		t.Fatal("default should preserve the original raster")
	}
	for _, tc := range []struct{ scale, width int }{{10, 1}, {50, 4}} {
		got := prepareScreenshotPNG(src, config.ScreenshotOutput{ScalePercent: tc.scale, CornerRadius: config.MaxScreenshotCornerRadius})
		if got.Bounds() != image.Rect(0, 0, tc.width, 1) {
			t.Fatalf("scale %d%%: bounds = %v, want %d×1", tc.scale, got.Bounds(), tc.width)
		}
		for x := range tc.width {
			if p := got.At(x, 0); p != src.RGBAAt(8, 13) {
				t.Errorf("scale %d%%, pixel %d = %v, want preserved color and alpha", tc.scale, x, p)
			}
		}
	}
}
