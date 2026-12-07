package workspace

import (
	"image"
	"image/color"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Each host covers one frozen display. Selection is the entire composed image
// in display-local points, possibly extending beyond the viewport. Keeping
// that same transform across hosts makes their canvases one shared document.
type shotOverlayHost struct {
	Window        *mygo.Window
	Display       ui.Rect
	Selection     ui.Rect
	Controls      bool
	SetView       func(func(*ui.Context))
	PixelPosition func(image.Point) image.Point
	PixelAt       func(x, y float32) (image.Point, color.NRGBA, bool)
}

type mountShotOverlay func(img *image.RGBA, hosts []shotOverlayHost, dismiss func())
