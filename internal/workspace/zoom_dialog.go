package workspace

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

const dialogZoomDuration = 200 * time.Millisecond

// dialogZoom is per presentation; redraws of a live dialog don't restart it.
// An absent origin (e.g. a window close request) starts at the window center.
type dialogZoom struct {
	origin   ui.Point
	anchored bool
	start    time.Time
}

func zoomFromPoint(x, y float32) dialogZoom {
	return dialogZoom{origin: ui.Point{X: x, Y: y}, anchored: true}
}

func zoomFromTrigger(trigger ui.Element) dialogZoom {
	r := trigger.LayoutBounds()
	if r.W <= 0 || r.H <= 0 {
		return dialogZoom{}
	}
	x, y := trigger.LocalToWindow(r.W/2, r.H/2)
	return zoomFromPoint(x, y)
}

func (z *dialogZoom) progress(c *ui.Context) float32 {
	now := c.Now()
	if c.Preferences().ReduceMotion {
		z.start = now.Add(-dialogZoomDuration)
		return 1
	}
	if z.start.IsZero() {
		z.start = now
	}
	t := float32(now.Sub(z.start)) / float32(dialogZoomDuration)
	if t >= 1 {
		return 1
	}
	c.AnimationFrame()
	left := 1 - max(t, 0)
	return 1 - left*left*left
}

type zoomDialogOptions struct {
	title, description string
	width, height      float32
	alert, outside     bool
	close              func()
}

// Keep the modal scope fixed: only the foreground panel transforms. The blur
// samples the already-painted window, never the panel or its controls.
func zoomDialog(c *ui.Context, zoom *dialogZoom, opts zoomDialogOptions, content func(ui.Element)) {
	ui.Overlay(c, func() {
		backdrop := ui.Box(c).Absolute().Left(0).Right(0).Top(0).Bottom(0).Center().Modal().Material(dialogBackdrop{})
		if opts.outside && opts.close != nil {
			backdrop.OnClick(opts.close)
		}
		backdrop.Children(func() {
			panel := ui.Column(c).Role(ui.RoleDialog).Label(opts.title).Width(opts.width).MaxWidthPercent(94).MaxHeightPercent(94).
				Background(panelSurface(c)).Radius(dialogCornerRadius).Border(1, c.Theme().Border).Shadow(0, 8, 28, 0, ui.RGBA(0, 0, 0, .22))
			if opts.alert {
				panel.Role(ui.RoleAlertDialog).Description(opts.description)
			}
			if opts.height > 0 {
				panel.Height(opts.height)
			}
			if opts.outside {
				// Blank space inside the panel must not activate the backdrop.
				panel.OnClick(func() {})
			}
			if t := zoom.progress(c); t < 1 {
				scale := .24 + .76*t
				x, y := float32(0), float32(0)
				if zoom.anchored {
					w, h := c.Size()
					x = (clampDialogOrigin(zoom.origin.X, w) - w/2) * (1 - t)
					y = (clampDialogOrigin(zoom.origin.Y, h) - h/2) * (1 - t)
				} else {
					scale = .78 + .22*t
				}
				panel.Transform(ui.Scaling(scale, scale).Then(ui.Translation(x, y))).Opacity(.50 + .50*t)
			}
			panel.Children(func() { content(panel) })
			if opts.close != nil && panel.OverlayShortcut(0, ui.KeyEscape) {
				opts.close()
			}
		})
	})
}

func clampDialogOrigin(x, size float32) float32 { return min(max(x, 0), size) }

type dialogBackdrop struct{}

func (dialogBackdrop) PaintMaterial(p *ui.Painter, r ui.Rect, radii [4]float32) {
	glass.Blur{Radius: 8}.PaintMaterial(p, r, radii)
	p.Fill(r, ui.RGBA(0, 0, 0, .26), 0)
}
