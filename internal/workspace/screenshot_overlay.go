package workspace

import (
	"image"
	"image/color"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Each host covers one frozen display. Selection is the entire composed image
// in display-local points, possibly extending beyond the viewport. Keeping
// that same transform across hosts makes their canvases one shared document.
type shotOverlayHost struct {
	Window        *mygo.Window
	Frame         mygo.Rectangle // the window on screen, in MyGo points from the primary display's top-left corner
	Display       ui.Rect
	Selection     ui.Rect
	Controls      bool
	SetView       func(func(*ui.Context))
	PixelPosition func(image.Point) image.Point
	PixelAt       func(x, y float32) (image.Point, color.NRGBA, bool)
}

// screenRect places display-local points on the desktop as a whole-point
// MyGo rectangle, so a pinned copy of the document covers the frozen pixels.
func (h *shotOverlayHost) screenRect(local ui.Rect) mygo.Rectangle {
	round := func(v float32) int { return int(math.Round(float64(v))) }
	return mygo.Rectangle{X: h.Frame.X + round(local.X), Y: h.Frame.Y + round(local.Y), Width: max(1, round(local.W)), Height: max(1, round(local.H))}
}

type mountShotOverlay func(img *image.RGBA, hosts []shotOverlayHost, dismiss func())
