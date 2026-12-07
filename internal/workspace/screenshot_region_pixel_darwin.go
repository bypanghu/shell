package workspace

import (
	"fmt"
	"image"
	"image/color"
	"runtime"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

const regionKeyH = 4 // kVK_ANSI_H, also the key mapping used by MyGo.

// cacheRegionPixels runs on the capture worker once per frozen display. Use
// the native image dimensions and the same sRGB conversion as region export.
// Pointer events only index this immutable raster, never redraw the CGImage.
func cacheRegionPixels(q *regionQuartz, src objc.ID, width, height int) *image.RGBA {
	if src == 0 || width <= 0 || height <= 0 || width > (64*1024*1024)/height {
		return nil
	}
	space := q.colorSpaceWithName(regionString("kCGColorSpaceSRGB"))
	if space == 0 {
		return nil
	}
	pixels := image.NewRGBA(image.Rect(0, 0, width, height))
	var pin runtime.Pinner
	pin.Pin(&pixels.Pix[0])
	defer pin.Unpin()
	const premultipliedRGBA = 4<<12 | 1 // kCGBitmapByteOrder32Big | kCGImageAlphaPremultipliedLast
	bitmap := q.bitmapContext(&pixels.Pix[0], width, height, 8, pixels.Stride, space, premultipliedRGBA)
	q.releaseColorSpace(space)
	if bitmap == 0 {
		return nil
	}
	defer q.releaseContext(bitmap)
	q.drawImage(bitmap, regionRect{Size: regionSize{float64(width), float64(height)}}, src)
	return pixels
}

type regionPixelSample struct {
	point image.Point
	rgb   color.NRGBA
}

func sampleRegionPixel(frame regionRect, pixels *image.RGBA, mouse regionPoint) (regionPixelSample, bool) {
	if pixels == nil || pixels.Bounds().Empty() {
		return regionPixelSample{}, false
	}
	// AppKit uses a bottom-left origin. Include the left and top edges (not
	// the right or bottom), making coordinates half-open in pixel space.
	if !(mouse.X >= frame.Origin.X && mouse.X < frame.right() && mouse.Y <= frame.top() && mouse.Y > frame.Origin.Y) {
		return regionPixelSample{}, false
	}
	bounds := pixels.Bounds()
	x := min(int((mouse.X-frame.Origin.X)*float64(bounds.Dx())/frame.Size.Width), bounds.Dx()-1)
	y := min(int((frame.top()-mouse.Y)*float64(bounds.Dy())/frame.Size.Height), bounds.Dy()-1)
	point := image.Pt(x, y)
	rgba := pixels.RGBAAt(bounds.Min.X+x, bounds.Min.Y+y)
	return regionPixelSample{point, color.NRGBAModel.Convert(rgba).(color.NRGBA)}, true
}

type regionPixelOverlay struct {
	frame                              regionRect
	pixels                             *image.RGBA
	panel, swatch, value, coords, hint objc.ID
}

// Core Animation layers are owned by their display overlay, and all HUD state
// (including the feedback timer callback) is accessed on the main thread.
type regionPixelHUD struct {
	pixelOverlays []regionPixelOverlay
	pixelOverlay  *regionPixelOverlay
	pixelSample   regionPixelSample
	pixelFeedback string
	pixelTimer    *time.Timer
}

const regionPixelHint = "H 复制色号"

func regionPixelColor(r, g, b uint8) objc.ID {
	return regionClass("NSColor").Send(objc.RegisterName("colorWithSRGBRed:green:blue:alpha:"), float64(r)/255, float64(g)/255, float64(b)/255, 1.0).Send(objc.RegisterName("CGColor"))
}

func (p *regionPixelHUD) addPixelOverlay(root objc.ID, frame regionRect, scale float64, pixels *image.RGBA) {
	if pixels == nil {
		return
	}
	const width, height, inset = 156.0, 64.0, 12.0
	layer := objc.RegisterName("layer")
	setFrame := objc.RegisterName("setFrame:")
	addSublayer := objc.RegisterName("addSublayer:")
	setBackground := objc.RegisterName("setBackgroundColor:")
	setCornerRadius := objc.RegisterName("setCornerRadius:")
	panel := regionClass("CALayer").Send(layer)
	panel.Send(setFrame, regionRect{regionPoint{max(0, frame.Size.Width-width-inset), inset}, regionSize{width, height}})
	panel.Send(setBackground, regionPixelColor(35, 35, 39))
	panel.Send(setCornerRadius, 6.0)
	panel.Send(objc.RegisterName("setHidden:"), true)
	root.Send(addSublayer, panel)

	swatch := regionClass("CALayer").Send(layer)
	swatch.Send(setFrame, regionRect{regionPoint{10, 39}, regionSize{14, 14}})
	swatch.Send(setCornerRadius, 3.0)
	swatch.Send(objc.RegisterName("setBorderWidth:"), 1.0)
	swatch.Send(objc.RegisterName("setBorderColor:"), regionPixelColor(125, 125, 130))
	panel.Send(addSublayer, swatch)

	ink := regionPixelColor(237, 237, 241)
	muted := regionPixelColor(194, 194, 201)
	fontClass := regionClass("NSFont")
	text := func(x, y, size, weight float64, foreground objc.ID, tabular bool) objc.ID {
		name := "systemFontOfSize:weight:"
		if tabular {
			name = "monospacedDigitSystemFontOfSize:weight:"
		}
		label := regionClass("CATextLayer").Send(layer)
		label.Send(setFrame, regionRect{regionPoint{x, y}, regionSize{width - x - 10, 17}})
		label.Send(objc.RegisterName("setContentsScale:"), scale)
		label.Send(objc.RegisterName("setFont:"), fontClass.Send(objc.RegisterName(name), size, weight))
		label.Send(objc.RegisterName("setFontSize:"), size)
		label.Send(objc.RegisterName("setForegroundColor:"), foreground)
		panel.Send(addSublayer, label)
		return label
	}
	p.pixelOverlays = append(p.pixelOverlays, regionPixelOverlay{
		frame: frame, pixels: pixels, panel: panel, swatch: swatch,
		value:  text(30, 38, 13, 0.23, ink, true),
		coords: text(10, 21, 12, 0, ink, true),
		hint:   text(10, 5, 11, 0, muted, false),
	})
}

func regionPixelTransaction() func() {
	transaction := regionClass("CATransaction")
	transaction.Send(objc.RegisterName("begin"))
	transaction.Send(objc.RegisterName("setDisableActions:"), true)
	return func() { transaction.Send(objc.RegisterName("commit")) }
}

func (p *regionPixelHUD) updatePixel(mouse regionPoint) {
	for i := range p.pixelOverlays {
		o := &p.pixelOverlays[i]
		sample, ok := sampleRegionPixel(o.frame, o.pixels, mouse)
		if !ok {
			continue
		}
		if o == p.pixelOverlay && sample == p.pixelSample {
			return
		}
		defer regionPixelTransaction()()
		setHidden := objc.RegisterName("setHidden:")
		switchedDisplay := o != p.pixelOverlay
		if switchedDisplay {
			if p.pixelOverlay != nil {
				p.pixelOverlay.panel.Send(setHidden, true)
			}
			o.panel.Send(setHidden, false)
			p.pixelOverlay = o
			p.drawPixelHint()
		}
		setString := objc.RegisterName("setString:")
		if switchedDisplay || sample.rgb != p.pixelSample.rgb {
			o.value.Send(setString, regionString(screenshotPixelHex(sample.rgb)))
			o.swatch.Send(objc.RegisterName("setBackgroundColor:"), regionPixelColor(sample.rgb.R, sample.rgb.G, sample.rgb.B))
		}
		if switchedDisplay || sample.point != p.pixelSample.point {
			o.coords.Send(setString, regionString(fmt.Sprintf("x: %d   y: %d", sample.point.X, sample.point.Y)))
		}
		p.pixelSample = sample
		return
	}
	p.hidePixelPanel()
}

func (p *regionPixelHUD) hidePixelPanel() {
	if p.pixelOverlay != nil {
		defer regionPixelTransaction()()
		p.pixelOverlay.panel.Send(objc.RegisterName("setHidden:"), true)
		p.pixelOverlay = nil
	}
}

func (p *regionPixelHUD) drawPixelHint() {
	if p.pixelOverlay == nil {
		return
	}
	text := p.pixelFeedback
	if text == "" {
		text = regionPixelHint
	}
	p.pixelOverlay.hint.Send(objc.RegisterName("setString:"), regionString(text))
}

// copyPixel handles only plain H, using the actual mouse position rather than
// the key window's coordinates or the last event (which may be on a different
// display). No selection or picker completion state is changed.
func (p *regionPixelHUD) copyPixel(event objc.ID) {
	const disallowedModifiers = 1<<17 | 1<<18 | 1<<19 | 1<<20 // shift, control, option, command
	if objc.Send[bool](event, objc.RegisterName("isARepeat")) || objc.Send[uint](event, objc.RegisterName("modifierFlags"))&disallowedModifiers != 0 {
		return
	}
	mouse := objc.Send[regionPoint](regionClass("NSEvent"), objc.RegisterName("mouseLocation"))
	if !p.copyHoveredPixel(mouse, func(hex string) error {
		return mygo.Clipboard.Write(transfer.New(transfer.NewItem(transfer.Bytes(transfer.Text, []byte(hex)))))
	}) {
		return
	}
	if p.pixelTimer != nil {
		p.pixelTimer.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(1400*time.Millisecond, func() {
		mygo.RunOnMain(func() {
			if p.pixelTimer != timer {
				return
			}
			p.pixelTimer = nil
			p.pixelFeedback = ""
			p.drawPixelHint()
		})
	})
	p.pixelTimer = timer
}

func (p *regionPixelHUD) copyHoveredPixel(mouse regionPoint, write func(string) error) bool {
	p.updatePixel(mouse)
	if p.pixelOverlay == nil {
		return false
	}
	hex := screenshotPixelHex(p.pixelSample.rgb)
	p.pixelFeedback = "已复制 " + hex
	if err := write(hex); err != nil {
		p.pixelFeedback = "无法复制"
	}
	p.drawPixelHint()
	return true
}

func (p *regionPixelHUD) hidePixel() {
	if p.pixelTimer != nil {
		p.pixelTimer.Stop()
		p.pixelTimer = nil
	}
	p.pixelFeedback = ""
	p.hidePixelPanel()
}

func (p *regionPixelHUD) clearPixel() {
	p.hidePixel()
	p.pixelOverlays = nil
}
