package workspace

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

const regionSnapshotTimeout = 15 * time.Second

type regionDisplay struct {
	id    uint32
	frame regionRect
	scale float64
}

type regionSnapshot struct {
	regionDisplay
	image  objc.ID     // retained CGImageRef, released after overlay teardown
	pixels *image.RGBA // read-only, display-native sRGB for the picker/editor HUD
}

func regionClass(name string) objc.ID { return objc.ID(objc.GetClass(name)) }
func regionString(s string) objc.ID {
	return regionClass("NSString").Send(objc.RegisterName("stringWithUTF8String:"), s)
}

// Cocoa can be used from a Go worker for snapshots, but it doesn't have an
// autorelease pool there. Pin the pool to its creating OS thread.
func regionAutoreleasePool() func() {
	runtime.LockOSThread()
	pool := regionClass("NSAutoreleasePool").Send(objc.RegisterName("new"))
	return func() {
		pool.Send(objc.RegisterName("drain"))
		runtime.UnlockOSThread()
	}
}

// Active screens, including negative desktop coordinates. Mirrored screens
// sharing identical frames represent one logical display to the selector.
// Apple orders the primary (menu bar) display first in NSScreen.screens;
// NSScreen.mainScreen would instead follow the currently focused window.
func listRegionDisplays() []regionDisplay {
	screens := regionClass("NSScreen").Send(objc.RegisterName("screens"))
	numberKey := regionString("NSScreenNumber")
	var displays []regionDisplay
	seen := make(map[regionRect]bool)
	for i, n := uint(0), objc.Send[uint](screens, objc.RegisterName("count")); i < n; i++ {
		screen := screens.Send(objc.RegisterName("objectAtIndex:"), i)
		description := screen.Send(objc.RegisterName("deviceDescription"))
		number := description.Send(objc.RegisterName("objectForKey:"), numberKey)
		frame := objc.Send[regionRect](screen, objc.RegisterName("frame"))
		scale := objc.Send[float64](screen, objc.RegisterName("backingScaleFactor"))
		if number == 0 || frame.empty() || scale <= 0 || seen[frame] {
			continue
		}
		seen[frame] = true
		displays = append(displays, regionDisplay{objc.Send[uint32](number, objc.RegisterName("unsignedIntValue")), frame, scale})
	}
	return displays
}

type regionQuartz struct {
	retain             func(objc.ID) objc.ID
	release            func(objc.ID)
	displayImage       func(uint32) objc.ID
	imageWidth         func(objc.ID) int
	imageHeight        func(objc.ID) int
	colorSpaceWithName func(objc.ID) objc.ID
	releaseColorSpace  func(objc.ID)
	bitmapContext      func(*byte, int, int, int, int, objc.ID, uint32) objc.ID
	releaseContext     func(objc.ID)
	setInterpolation   func(objc.ID, int32)
	drawImage          func(objc.ID, regionRect, objc.ID)
}

var loadRegionQuartz = sync.OnceValues(func() (*regionQuartz, error) {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil, err
	}
	q := new(regionQuartz)
	for _, f := range []struct {
		name string
		fn   any
	}{
		{"CGImageRetain", &q.retain}, {"CGImageRelease", &q.release},
		{"CGImageGetWidth", &q.imageWidth}, {"CGImageGetHeight", &q.imageHeight},
		{"CGColorSpaceCreateWithName", &q.colorSpaceWithName}, {"CGColorSpaceRelease", &q.releaseColorSpace},
		{"CGBitmapContextCreate", &q.bitmapContext}, {"CGContextRelease", &q.releaseContext},
		{"CGContextSetInterpolationQuality", &q.setInterpolation}, {"CGContextDrawImage", &q.drawImage},
	} {
		sym, err := purego.Dlsym(lib, f.name)
		if err != nil {
			_ = purego.Dlclose(lib)
			return nil, err
		}
		purego.RegisterFunc(f.fn, sym)
	}
	// This function is obsolete on macOS 15, so resolve it only as an optional
	// fallback for macOS 13, where SCScreenshotManager is unavailable.
	if sym, err := purego.Dlsym(lib, "CGDisplayCreateImage"); err == nil {
		purego.RegisterFunc(&q.displayImage, sym)
	}
	return q, nil
})

var loadRegionScreenshotManager = sync.OnceValue(func() objc.ID {
	if _, err := purego.Dlopen("/System/Library/Frameworks/ScreenCaptureKit.framework/ScreenCaptureKit", purego.RTLD_LAZY|purego.RTLD_LOCAL); err != nil {
		return 0
	}
	return regionClass("SCScreenshotManager")
})

// The callback and cancellation compete to publish exactly one result. If
// cancellation wins, a late callback releases its own native reference.
func awaitRegionSnapshot(ctx context.Context, start func(objc.Block), retain func(objc.ID) objc.ID, release func(objc.ID)) (objc.ID, error) {
	type result struct {
		value objc.ID
		err   error
	}
	results := make(chan result, 1)
	var publish sync.Once
	callback := objc.NewBlock(func(_ objc.Block, value, nsErr objc.ID) {
		res := result{}
		switch {
		case nsErr != 0:
			message := nsErr.Send(objc.RegisterName("localizedDescription"))
			res.err = errors.New(objc.Send[string](message, objc.RegisterName("UTF8String")))
		case value == 0:
			res.err = errors.New("无法读取屏幕图像")
		default:
			res.value = retain(value)
		}
		publish.Do(func() {
			results <- res
			res.value = 0 // ownership transferred
		})
		if res.value != 0 {
			release(res.value)
		}
	})
	defer callback.Release()
	start(callback)
	select {
	case res := <-results:
		return res.value, res.err
	case <-ctx.Done():
		publish.Do(func() { results <- result{err: ctx.Err()} })
		res := <-results
		if res.value != 0 {
			release(res.value)
		}
		return 0, ctx.Err()
	}
}

func releaseRegionObject(value objc.ID) { value.Send(objc.RegisterName("release")) }

func snapshotRegionDisplays(ctx context.Context, q *regionQuartz, displays []regionDisplay) ([]regionSnapshot, error) {
	defer regionAutoreleasePool()()
	ctx, cancel := context.WithTimeout(ctx, regionSnapshotTimeout)
	defer cancel()
	manager := loadRegionScreenshotManager()
	var scDisplays objc.ID
	if manager != 0 {
		content, err := awaitRegionSnapshot(ctx, func(completion objc.Block) {
			regionClass("SCShareableContent").Send(objc.RegisterName("getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:"), false, true, completion)
		}, func(value objc.ID) objc.ID { return value.Send(objc.RegisterName("retain")) }, releaseRegionObject)
		if err != nil {
			return nil, err
		}
		defer releaseRegionObject(content)
		scDisplays = content.Send(objc.RegisterName("displays"))
	}

	// Match by display ID, never by array position or screen size. The APIs
	// need not enumerate the same way, even for identical adjacent monitors.
	byID := make(map[uint32]objc.ID)
	for i, n := uint(0), objc.Send[uint](scDisplays, objc.RegisterName("count")); i < n; i++ {
		display := scDisplays.Send(objc.RegisterName("objectAtIndex:"), i)
		byID[objc.Send[uint32](display, objc.RegisterName("displayID"))] = display
	}

	var snapshots []regionSnapshot
	for _, display := range displays {
		if err := ctx.Err(); err != nil {
			releaseRegionSnapshots(q, snapshots)
			return nil, err
		}
		var img objc.ID
		var err error
		switch {
		case manager == 0 && q.displayImage != nil:
			img = q.displayImage(display.id)
		case manager != 0 && byID[display.id] != 0:
			img, err = snapshotRegionDisplay(ctx, q, manager, byID[display.id], display)
		}
		if img == 0 || err != nil {
			releaseRegionSnapshots(q, snapshots)
			if err != nil {
				return nil, fmt.Errorf("无法读取显示器 %d：%w", display.id, err)
			}
			return nil, fmt.Errorf("无法读取显示器 %d", display.id)
		}
		snapshots = append(snapshots, regionSnapshot{regionDisplay: display, image: img})
	}
	// Capture every display before converting any image, so a slow cache
	// conversion cannot increase the time between native desktop snapshots.
	for i := range snapshots {
		if err := ctx.Err(); err != nil {
			releaseRegionSnapshots(q, snapshots)
			return nil, err
		}
		snapshot := &snapshots[i]
		snapshot.pixels = cacheRegionPixels(q, snapshot.image, q.imageWidth(snapshot.image), q.imageHeight(snapshot.image))
	}
	return snapshots, nil
}

func snapshotRegionDisplay(ctx context.Context, q *regionQuartz, manager, scDisplay objc.ID, display regionDisplay) (objc.ID, error) {
	filter := regionClass("SCContentFilter").Send(objc.RegisterName("alloc")).Send(objc.RegisterName("initWithDisplay:excludingWindows:"), scDisplay, regionClass("NSArray").Send(objc.RegisterName("array")))
	defer releaseRegionObject(filter)
	includeMenuBar := objc.RegisterName("setIncludeMenuBar:") // macOS 14.2+
	if objc.Send[bool](filter, objc.RegisterName("respondsToSelector:"), includeMenuBar) {
		filter.Send(includeMenuBar, true)
	}
	config := regionClass("SCStreamConfiguration").Send(objc.RegisterName("new"))
	defer releaseRegionObject(config)
	config.Send(objc.RegisterName("setWidth:"), int(math.Round(display.frame.Size.Width*display.scale)))
	config.Send(objc.RegisterName("setHeight:"), int(math.Round(display.frame.Size.Height*display.scale)))
	config.Send(objc.RegisterName("setShowsCursor:"), false)
	return awaitRegionSnapshot(ctx, func(completion objc.Block) {
		manager.Send(objc.RegisterName("captureImageWithFilter:configuration:completionHandler:"), filter, config, completion)
	}, q.retain, q.release)
}

func releaseRegionSnapshots(q *regionQuartz, snapshots []regionSnapshot) {
	for _, snapshot := range snapshots {
		q.release(snapshot.image)
	}
}

func screenshotRegionRaster(snapshots []regionSnapshot, selection regionRect) regionRaster {
	if selection.empty() {
		return regionRaster{}
	}
	var scale float64
	for _, snapshot := range snapshots {
		if !snapshot.frame.intersection(selection).empty() {
			scale = max(scale, snapshot.scale)
		}
	}
	return rasterizeRegion(selection, scale)
}

func composeRegion(q *regionQuartz, snapshots []regionSnapshot, selection regionRect) (*image.RGBA, error) {
	raster := screenshotRegionRaster(snapshots, selection)
	if raster.scale == 0 {
		return nil, nil
	}
	w, h := raster.bounds.Dx(), raster.bounds.Dy()
	// Cap allocations for exceptionally large or sparse display arrangements.
	if w <= 0 || h <= 0 || w > (64*1024*1024)/h {
		return nil, errors.New("截图选区过大")
	}
	defer regionAutoreleasePool()()
	colorSpace := q.colorSpaceWithName(regionString("kCGColorSpaceSRGB"))
	if colorSpace == 0 {
		return nil, errors.New("无法创建截图颜色空间")
	}
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	var pin runtime.Pinner
	pin.Pin(&out.Pix[0])
	defer pin.Unpin()
	const premultipliedRGBA = 4<<12 | 1 // kCGBitmapByteOrder32Big | kCGImageAlphaPremultipliedLast
	bitmap := q.bitmapContext(&out.Pix[0], w, h, 8, out.Stride, colorSpace, premultipliedRGBA)
	q.releaseColorSpace(colorSpace)
	if bitmap == 0 {
		return nil, errors.New("无法创建截图画布")
	}
	defer q.releaseContext(bitmap)
	// Upscale lower-density displays without mixing their source pixel colors.
	const interpolationNone = 1
	q.setInterpolation(bitmap, interpolationNone)
	for _, snapshot := range snapshots {
		if !snapshot.frame.intersection(selection).empty() {
			q.drawImage(bitmap, raster.frameInBitmap(snapshot.frame), snapshot.image)
		}
	}
	return out, nil
}
