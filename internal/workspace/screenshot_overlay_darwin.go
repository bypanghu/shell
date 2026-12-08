package workspace

import (
	"context"
	"errors"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type regionWindow struct {
	window *mygo.Window
	view   func(*ui.Context)
}

// All session and AppKit state is main-thread-only. These channels let the
// capture worker compose a confirmed rectangle while the panels stay visible.
type screenshotOverlay struct {
	picker    regionPicker
	windows   []*regionWindow
	selection chan regionRect
	done      chan struct{}
	closed    bool
	err       error

	screenWatcher, spaceCenter, spaceWatcher objc.ID
}

// runScreenshotOverlay retains the original display captures through editing;
// neither the selection transition nor an export ever captures again.
func runScreenshotOverlay(ctx context.Context, region bool, setDismiss func(func()), mount mountShotOverlay) error {
	var displays []regionDisplay
	mygo.RunOnMain(func() {
		if ctx.Err() == nil {
			defer regionAutoreleasePool()()
			displays = listRegionDisplays()
		}
	})
	if ctx.Err() != nil {
		return nil
	}
	if len(displays) == 0 {
		return errors.New("没有可用的显示器")
	}
	captureDisplays := displays
	if !region {
		captureDisplays = displays[:1] // NSScreen.screens starts with the primary display.
	}
	q, err := loadRegionQuartz()
	if err != nil {
		return err
	}
	snapshots, err := snapshotRegionDisplays(ctx, q, captureDisplays)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	defer releaseRegionSnapshots(q, snapshots)

	s := &screenshotOverlay{selection: make(chan regionRect, 1), done: make(chan struct{})}
	mygo.RunOnMain(func() {
		if ctx.Err() != nil {
			return
		}
		defer regionAutoreleasePool()()
		if !slices.Equal(displays, listRegionDisplays()) {
			s.fail(errors.New("显示器配置已改变，请重新截图"))
			return
		}
		setDismiss(s.close)
		if err := s.present(snapshots, region); err != nil {
			s.fail(err)
		}
	})

	select {
	case <-s.done:
		return s.err
	case <-ctx.Done():
		mygo.RunOnMain(s.close)
		return nil
	case selection := <-s.selection:
		img, err := composeRegion(q, snapshots, selection)
		mygo.RunOnMain(func() {
			if s.closed || ctx.Err() != nil {
				return
			}
			switch {
			case err != nil:
				s.fail(err)
			case img == nil:
				s.close()
			default:
				defer regionAutoreleasePool()()
				s.edit(q, snapshots, selection, img, mount)
			}
		})
	}
	// Keep the workspace busy until the editing session itself is gone.
	select {
	case <-s.done:
		return s.err
	case <-ctx.Done():
		mygo.RunOnMain(s.close)
		return nil
	}
}

func (s *screenshotOverlay) present(snapshots []regionSnapshot, region bool) error {
	p := &s.picker
	p.selectRect = func(r regionRect) { s.selection <- r }
	p.dismiss = s.close
	if err := p.prepare(snapshots); err != nil {
		return err
	}
	// Precreate all native MyGo surfaces while hidden. macOS can restrict a
	// single window to one display's Space, so each screen gets a host.
	for _, snapshot := range snapshots {
		host := new(regionWindow)
		host.window = mygo.NewWindow(mygo.WindowOptions{
			Hidden: true, Frameless: true, Panel: true, Transparent: true,
			DisableMove: true, DisableResize: true, DisableShadow: true,
			Width: int(math.Ceil(snapshot.frame.Size.Width)), Height: int(math.Ceil(snapshot.frame.Size.Height)),
			Content: ui.View(func(c *ui.Context) {
				if host.view != nil {
					host.view(c)
				}
				// Quartz may pass clicks through completely clear regions. A
				// one-alpha-unit backing keeps the entire frozen display interactive.
				c.Root().Background(ui.RGBA(0, 0, 0, 1.0/255))
			}),
		})
		s.windows = append(s.windows, host)
		if host.window == nil || host.window.IsDestroyed() || host.window.NativeHandle() == 0 {
			return errors.New("无法创建截图编辑浮层")
		}
		host.window.OnClosed(s.close)
		native := objc.ID(host.window.NativeHandle())
		// MyGo's Frameless keeps the titled style with a hidden title bar;
		// strip it here so there are no borders or title insets in the overlay.
		native.Send(objc.RegisterName("setStyleMask:"), uint(regionNonactivatingPanel))
		configureRegionPanel(native, regionScreenSaverLevel+1)
	}
	s.screenWatcher = observeRegionNotification(notificationCenter(), "NSApplicationDidChangeScreenParametersNotification", 0, s.close)
	workspace := regionClass("NSWorkspace").Send(objc.RegisterName("sharedWorkspace"))
	s.spaceCenter = workspace.Send(objc.RegisterName("notificationCenter"))
	s.spaceWatcher = observeRegionNotification(s.spaceCenter, "NSWorkspaceActiveSpaceDidChangeNotification", 0, s.close)

	var initial regionRect
	if !region {
		initial = snapshots[0].frame
	}
	if err := p.present(initial); err != nil {
		return err
	}
	if !region {
		p.confirm(initial) // the full-screen command requires no additional click or drag
	}
	return nil
}

func (s *screenshotOverlay) edit(q *regionQuartz, snapshots []regionSnapshot, selection regionRect, img *image.RGBA, mount mountShotOverlay) {
	raster := screenshotRegionRaster(snapshots, selection)
	// Use the greatest selected area for controls. Ties prefer the primary
	// display because it is first, keeping placement deterministic.
	controls, best := 0, 0.0
	for i, snapshot := range snapshots {
		part := snapshot.frame.intersection(selection)
		if area := part.Size.Width * part.Size.Height; area > best {
			controls, best = i, area
		}
	}
	hosts := make([]shotOverlayHost, len(s.windows))
	for i, host := range s.windows {
		snapshot := snapshots[i]
		frame := snapshot.frame
		native := objc.ID(host.window.NativeHandle())
		native.Send(objc.RegisterName("setFrame:display:"), frame, false)
		pixelWidth, pixelHeight := q.imageWidth(snapshot.image), q.imageHeight(snapshot.image)
		hosts[i] = shotOverlayHost{
			Window: host.window, Frame: host.window.Bounds(), Controls: i == controls,
			Display: ui.Rect{W: float32(frame.Size.Width), H: float32(frame.Size.Height)},
			Selection: ui.Rect{
				X: float32(float64(raster.bounds.Min.X)/raster.scale - frame.Origin.X),
				Y: float32(frame.top() - float64(raster.bounds.Max.Y)/raster.scale),
				W: float32(float64(raster.bounds.Dx()) / raster.scale),
				H: float32(float64(raster.bounds.Dy()) / raster.scale),
			},
			SetView: func(view func(*ui.Context)) {
				host.view = view
				host.window.Invalidate()
			},
			PixelPosition: func(p image.Point) image.Point {
				return selectionDisplayPixel(p, raster, frame, pixelWidth, pixelHeight)
			},
			PixelAt: func(x, y float32) (image.Point, color.NRGBA, bool) {
				sample, ok := sampleRegionPixel(frame, snapshot.pixels, regionPoint{
					X: frame.Origin.X + float64(x), Y: frame.top() - float64(y),
				})
				return sample.point, sample.rgb, ok
			},
		}
	}
	s.picker.releaseInput()
	mount(img, hosts, s.close)
	if s.closed {
		return
	}
	for _, host := range hosts {
		host.Window.ShowInactive()
	}
	active := hosts[controls].Window
	active.Focus()
	if !active.IsFocused() {
		s.fail(errors.New("无法聚焦截图编辑浮层"))
	}
}

// Project the output pixel's center through the same rounded display frame
// as Quartz composition, then back into that display's native pixel grid.
func selectionDisplayPixel(p image.Point, raster regionRaster, frame regionRect, width, height int) image.Point {
	f := raster.frameInBitmap(frame)
	if f.empty() || width <= 0 || height <= 0 {
		return p
	}
	x := (float64(p.X) + .5 - f.Origin.X) / f.Size.Width
	y := (float64(p.Y) + .5 - (float64(raster.bounds.Dy()) - f.top())) / f.Size.Height
	return image.Pt(min(width-1, max(0, int(x*float64(width)))), min(height-1, max(0, int(y*float64(height)))))
}

func (s *screenshotOverlay) fail(err error) {
	s.err = err
	s.close()
}

func (s *screenshotOverlay) close() {
	if s.closed {
		return
	}
	s.closed = true // Window.OnClosed may reenter close during Destroy.
	if s.screenWatcher != 0 {
		notificationCenter().Send(objc.RegisterName("removeObserver:"), s.screenWatcher)
	}
	if s.spaceWatcher != 0 {
		s.spaceCenter.Send(objc.RegisterName("removeObserver:"), s.spaceWatcher)
	}
	s.picker.close()
	for _, host := range s.windows {
		host.view = nil
		if host.window != nil {
			host.window.Destroy()
		}
	}
	s.windows = nil
	close(s.done)
}
