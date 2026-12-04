package workspace

import (
	"image"
	"math"
)

// AppKit and Quartz bitmap drawing both use a bottom-left origin. Keep the
// drag and display frames in global AppKit points until composing the image.
type regionPoint struct{ X, Y float64 }
type regionSize struct{ Width, Height float64 }
type regionRect struct {
	Origin regionPoint
	Size   regionSize
}

func regionRectBetween(a, b regionPoint) regionRect {
	return regionRect{regionPoint{min(a.X, b.X), min(a.Y, b.Y)}, regionSize{math.Abs(a.X - b.X), math.Abs(a.Y - b.Y)}}
}

func (r regionRect) right() float64 { return r.Origin.X + r.Size.Width }
func (r regionRect) top() float64   { return r.Origin.Y + r.Size.Height }
func (r regionRect) empty() bool    { return r.Size.Width <= 0 || r.Size.Height <= 0 }
func (r regionRect) contains(p regionPoint) bool {
	return p.X >= r.Origin.X && p.X < r.right() && p.Y >= r.Origin.Y && p.Y < r.top()
}

func (r regionRect) intersection(other regionRect) regionRect {
	x, y := max(r.Origin.X, other.Origin.X), max(r.Origin.Y, other.Origin.Y)
	return regionRect{regionPoint{x, y}, regionSize{max(0, min(r.right(), other.right())-x), max(0, min(r.top(), other.top())-y)}}
}

// regionShadeRects tiles the display minus the selected part. These are panel-
// local point rectangles; full gray before the drag, no gray inside the drag.
func regionShadeRects(frame, selection regionRect) [4]regionRect {
	var tiles [4]regionRect
	cut := frame.intersection(selection)
	if cut.empty() {
		tiles[0].Size = frame.Size
		return tiles
	}
	x, y := cut.Origin.X-frame.Origin.X, cut.Origin.Y-frame.Origin.Y
	w, h := frame.Size.Width, frame.Size.Height
	tiles[0] = regionRect{regionPoint{}, regionSize{w, y}}
	tiles[1] = regionRect{regionPoint{0, y + cut.Size.Height}, regionSize{w, h - y - cut.Size.Height}}
	tiles[2] = regionRect{regionPoint{0, y}, regionSize{x, cut.Size.Height}}
	tiles[3] = regionRect{regionPoint{x + cut.Size.Width, y}, regionSize{w - x - cut.Size.Width, cut.Size.Height}}
	return tiles
}

type regionRaster struct {
	scale float64
	// Bottom-left pixel coordinates of the selection relative to the desktop.
	bounds image.Rectangle
}

func rasterizeRegion(selection regionRect, scale float64) regionRaster {
	return regionRaster{scale, image.Rect(
		int(math.Floor(selection.Origin.X*scale)), int(math.Floor(selection.Origin.Y*scale)),
		int(math.Ceil(selection.right()*scale)), int(math.Ceil(selection.top()*scale)),
	)}
}

// Round shared display edges identically. This avoids seams between adjacent
// displays at a fractional scale or when the selection crosses the origin.
func (r regionRaster) frameInBitmap(frame regionRect) regionRect {
	x, y := math.Round(frame.Origin.X*r.scale), math.Round(frame.Origin.Y*r.scale)
	return regionRect{regionPoint{x - float64(r.bounds.Min.X), y - float64(r.bounds.Min.Y)},
		regionSize{math.Round(frame.right()*r.scale) - x, math.Round(frame.top()*r.scale) - y}}
}
