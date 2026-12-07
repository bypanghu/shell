package workspace

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func TestScreenshotRegionSnapshotCallback(t *testing.T) {
	const imageRef objc.ID = 42
	retain := func(value objc.ID) objc.ID { return value }
	releases := 0
	release := func(value objc.ID) {
		if value != imageRef {
			t.Errorf("released %d, want %d", value, imageRef)
		}
		releases++
	}
	got, err := awaitRegionSnapshot(t.Context(), func(callback objc.Block) {
		callback.Invoke(imageRef, objc.ID(0)) // Must support a synchronous reply.
	}, retain, release)
	if err != nil || got != imageRef || releases != 0 {
		t.Fatalf("synchronous reply: value=%d err=%v releases=%d", got, err, releases)
	}

	ctx, cancel := context.WithCancel(t.Context())
	var late objc.Block
	got, err = awaitRegionSnapshot(ctx, func(callback objc.Block) {
		late = callback.Copy()
		cancel()
	}, retain, release)
	defer late.Release()
	if got != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled reply: value=%d err=%v", got, err)
	}
	late.Invoke(imageRef, objc.ID(0))
	if releases != 1 {
		t.Errorf("late reply releases=%d, want 1", releases)
	}
}

func TestScreenshotRegionCompose(t *testing.T) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_LAZY|purego.RTLD_LOCAL); err != nil {
		t.Fatal(err)
	}
	defer regionAutoreleasePool()()
	q, err := loadRegionQuartz()
	if err != nil {
		t.Fatal(err)
	}
	red := color.RGBA{R: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	green := color.RGBA{G: 255, A: 255}
	first := regionTestImage(t, 2, []color.RGBA{red, blue})
	second := regionTestImage(t, 4, []color.RGBA{green, green, green, green})
	// The left display is 1x and offset up and left. A drag crosses into a 2x
	// display, leaving one transparent corner above it and one below the left.
	snapshots := []regionSnapshot{
		{regionDisplay: regionDisplay{1, regionRect{regionPoint{-2, 0}, regionSize{2, 2}}, 1}, image: first},
		{regionDisplay: regionDisplay{2, regionRect{regionPoint{0, -1}, regionSize{2, 2}}, 2}, image: second},
	}
	single, err := composeRegion(q, snapshots, regionRect{regionPoint{-1, 1}, regionSize{1, 1}})
	if err != nil || single == nil || single.Bounds() != image.Rect(0, 0, 1, 1) || single.RGBAAt(0, 0) != red {
		t.Fatalf("upper-left 1x crop: image=%v, error=%v", single, err)
	}
	selection := regionRectBetween(regionPoint{1, -0.5}, regionPoint{-1, 1.5})
	out, err := composeRegion(q, snapshots, selection)
	if err != nil {
		t.Fatal(err)
	}
	if out == nil || out.Bounds() != image.Rect(0, 0, 4, 4) {
		t.Fatalf("mixed-scale crop is not 4x4: %v", out)
	}
	for _, check := range []struct {
		point image.Point
		want  color.RGBA
	}{
		{image.Pt(0, 0), red}, {image.Pt(0, 2), blue}, {image.Pt(0, 3), color.RGBA{}},
		{image.Pt(2, 0), color.RGBA{}}, {image.Pt(2, 1), green}, {image.Pt(3, 3), green},
	} {
		if got := out.RGBAAt(check.point.X, check.point.Y); got != check.want {
			t.Errorf("pixel %v = %v, want %v", check.point, got, check.want)
		}
	}
	if empty, err := composeRegion(q, snapshots, regionRectBetween(regionPoint{1, 0}, regionPoint{1, 0})); empty != nil || err != nil {
		t.Errorf("a click should return no image and no error, got %v, %v", empty, err)
	}
}

func regionTestImage(t *testing.T, width int, rows []color.RGBA) objc.ID {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, len(rows)))
	for y, row := range rows {
		for x := range width {
			img.SetRGBA(x, y, row)
		}
	}
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	raw := regionClass("NSData").Send(objc.RegisterName("dataWithBytes:length:"), &data.Bytes()[0], data.Len())
	rep := regionClass("NSBitmapImageRep").Send(objc.RegisterName("imageRepWithData:"), raw)
	cg := rep.Send(objc.RegisterName("CGImage"))
	if cg == 0 {
		t.Fatal("could not make synthetic CGImage")
	}
	return cg
}
