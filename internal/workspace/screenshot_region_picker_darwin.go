package workspace

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

const (
	regionNonactivatingPanel     = 1 << 7
	regionBackingBuffered        = 2
	regionScreenSaverLevel       = 1000
	regionCanJoinAllSpaces       = 1 << 0
	regionTransient              = 1 << 3
	regionIgnoresCycle           = 1 << 6
	regionFullScreenAuxiliary    = 1 << 8
	regionCanJoinAllApplications = 1 << 18
	regionMaskGray               = 96.0 / 255
	regionMaskOpacity            = 0.10
	regionEventLeftDown          = 1
	regionEventLeftUp            = 2
	regionEventRightDown         = 3
	regionEventMouseMoved        = 5
	regionEventLeftDragged       = 6
	regionEventKeyDown           = 10
	regionEventCursorUpdate      = 17
	regionKeyEscape              = 53
)

var loadRegionPanelClass = sync.OnceValues(func() (objc.Class, error) {
	return objc.RegisterClass("CyrosShellScreenshotRegionPanel", objc.GetClass("NSPanel"), nil, nil, []objc.MethodDef{
		{Cmd: objc.RegisterName("canBecomeKeyWindow"), Fn: func(objc.ID, objc.SEL) bool { return true }},
	})
})

type regionOverlay struct {
	frame   regionRect
	panel   objc.ID
	shade   [4]objc.ID
	outline objc.ID
}

type regionPicker struct {
	overlays  []regionOverlay
	result    chan regionRect
	keyPanel  objc.ID
	monitor   objc.ID
	observers []objc.ID
	cursor    objc.ID
	anchor    regionPoint
	dragging  bool
	finished  bool
}

// setDismiss exposes synchronous teardown to workspace shutdown. All AppKit
// objects, callbacks, and picker state are confined to the main thread.
func selectScreenshotRegion(ctx context.Context, snapshots []regionSnapshot, setDismiss func(func())) (regionRect, error) {
	p := &regionPicker{result: make(chan regionRect, 1)}
	var err error
	mygo.RunOnMain(func() {
		if ctx.Err() != nil {
			return
		}
		defer regionAutoreleasePool()()
		if !slices.EqualFunc(listRegionDisplays(), snapshots, func(display regionDisplay, snapshot regionSnapshot) bool {
			return display == snapshot.regionDisplay
		}) {
			err = errors.New("显示器配置已改变，请重新截图")
			return
		}
		setDismiss(func() { p.finish(regionRect{}) })
		err = p.present(snapshots)
		if err != nil {
			p.finish(regionRect{})
		}
	})
	if err != nil {
		return regionRect{}, err
	}
	select {
	case selection := <-p.result:
		return selection, nil
	case <-ctx.Done():
		mygo.RunOnMain(func() { p.finish(regionRect{}) })
		return regionRect{}, nil
	}
}

func (p *regionPicker) present(snapshots []regionSnapshot) error {
	cls, err := loadRegionPanelClass()
	if err != nil {
		return err
	}
	colors := regionClass("NSColor")
	shade := colors.Send(objc.RegisterName("colorWithSRGBRed:green:blue:alpha:"), regionMaskGray, regionMaskGray, regionMaskGray, regionMaskOpacity).Send(objc.RegisterName("CGColor"))
	accent := colors.Send(objc.RegisterName("controlAccentColor")).Send(objc.RegisterName("CGColor"))
	nsevent := regionClass("NSEvent")
	mouse := objc.Send[regionPoint](nsevent, objc.RegisterName("mouseLocation"))
	for _, snapshot := range snapshots {
		overlay, err := makeRegionOverlay(objc.ID(cls), snapshot, shade, accent)
		if err != nil {
			return err
		}
		p.overlays = append(p.overlays, overlay)
		if p.keyPanel == 0 || overlay.frame.contains(mouse) {
			p.keyPanel = overlay.panel
		}
	}
	p.redraw(regionRect{})

	const eventMask = uint64(1<<regionEventLeftDown | 1<<regionEventLeftUp | 1<<regionEventRightDown | 1<<regionEventMouseMoved | 1<<regionEventLeftDragged | 1<<regionEventKeyDown | 1<<regionEventCursorUpdate)
	monitor := objc.NewBlock(func(_ objc.Block, event objc.ID) objc.ID { return p.event(event) })
	p.monitor = nsevent.Send(objc.RegisterName("addLocalMonitorForEventsMatchingMask:handler:"), eventMask, monitor)
	monitor.Release()
	if p.monitor == 0 {
		return errors.New("无法监听区域截图事件")
	}

	for _, overlay := range p.overlays {
		overlay.panel.Send(objc.RegisterName("orderFrontRegardless"))
	}
	p.keyPanel.Send(objc.RegisterName("makeKeyWindow"))
	if !objc.Send[bool](p.keyPanel, objc.RegisterName("isKeyWindow")) {
		return errors.New("无法聚焦区域截图窗口")
	}
	p.cursor = regionClass("NSCursor").Send(objc.RegisterName("crosshairCursor"))
	p.cursor.Send(objc.RegisterName("push"))
	// Do not leave an overlay trapping input when another app or Space takes
	// key focus, or when displays are rearranged while the user is selecting.
	p.observe("NSWindowDidResignKeyNotification", p.keyPanel)
	p.observe("NSApplicationDidChangeScreenParametersNotification", 0)
	return nil
}

func makeRegionOverlay(cls objc.ID, snapshot regionSnapshot, shade, accent objc.ID) (regionOverlay, error) {
	frame := snapshot.frame
	panel := cls.Send(objc.RegisterName("alloc")).Send(objc.RegisterName("initWithContentRect:styleMask:backing:defer:"), frame, uint(regionNonactivatingPanel), uint(regionBackingBuffered), false)
	if panel == 0 {
		return regionOverlay{}, errors.New("无法创建区域截图窗口")
	}
	panel.Send(objc.RegisterName("setReleasedWhenClosed:"), false)
	panel.Send(objc.RegisterName("setHidesOnDeactivate:"), false)
	panel.Send(objc.RegisterName("setMovable:"), false)
	panel.Send(objc.RegisterName("setHasShadow:"), false)
	panel.Send(objc.RegisterName("setAcceptsMouseMovedEvents:"), true)
	panel.Send(objc.RegisterName("setLevel:"), regionScreenSaverLevel)
	panel.Send(objc.RegisterName("setCollectionBehavior:"), uint(regionCanJoinAllSpaces|regionTransient|regionIgnoresCycle|regionFullScreenAuxiliary|regionCanJoinAllApplications))
	panel.Send(objc.RegisterName("setFrame:display:"), frame, false)

	// The frozen image never changes. Move the shade and outline layers to
	// expose it without rasterizing each drag.
	view := panel.Send(objc.RegisterName("contentView"))
	view.Send(objc.RegisterName("setWantsLayer:"), true)
	root := view.Send(objc.RegisterName("layer"))
	layerClass := regionClass("CALayer")
	imageLayer := layerClass.Send(objc.RegisterName("layer"))
	imageLayer.Send(objc.RegisterName("setFrame:"), regionRect{Size: frame.Size})
	imageLayer.Send(objc.RegisterName("setContentsScale:"), snapshot.scale)
	imageLayer.Send(objc.RegisterName("setContents:"), snapshot.image)
	imageLayer.Send(objc.RegisterName("setMasksToBounds:"), true)
	root.Send(objc.RegisterName("addSublayer:"), imageLayer)
	overlay := regionOverlay{frame: frame, panel: panel}
	for i := range overlay.shade {
		layer := layerClass.Send(objc.RegisterName("layer"))
		layer.Send(objc.RegisterName("setBackgroundColor:"), shade)
		imageLayer.Send(objc.RegisterName("addSublayer:"), layer)
		overlay.shade[i] = layer
	}
	overlay.outline = layerClass.Send(objc.RegisterName("layer"))
	overlay.outline.Send(objc.RegisterName("setBorderWidth:"), 1.0)
	overlay.outline.Send(objc.RegisterName("setBorderColor:"), accent)
	imageLayer.Send(objc.RegisterName("addSublayer:"), overlay.outline)
	return overlay, nil
}

func (p *regionPicker) observe(name string, object objc.ID) {
	center := regionClass("NSNotificationCenter").Send(objc.RegisterName("defaultCenter"))
	callback := objc.NewBlock(func(_ objc.Block, _ objc.ID) { p.finish(regionRect{}) })
	defer callback.Release()
	p.observers = append(p.observers, center.Send(objc.RegisterName("addObserverForName:object:queue:usingBlock:"), regionString(name), object, objc.ID(0), callback))
}

func (p *regionPicker) redraw(selection regionRect) {
	transaction := regionClass("CATransaction")
	transaction.Send(objc.RegisterName("begin"))
	transaction.Send(objc.RegisterName("setDisableActions:"), true)
	defer transaction.Send(objc.RegisterName("commit"))
	setFrame := objc.RegisterName("setFrame:")
	for _, overlay := range p.overlays {
		for i, tile := range regionShadeRects(overlay.frame, selection) {
			overlay.shade[i].Send(setFrame, tile)
		}
		visible := !overlay.frame.intersection(selection).empty()
		overlay.outline.Send(objc.RegisterName("setHidden:"), !visible)
		if visible {
			// Draw the global outline, clipped by the panel instead of
			// inventing a border along the seam between displays.
			local := selection
			local.Origin.X -= overlay.frame.Origin.X
			local.Origin.Y -= overlay.frame.Origin.Y
			overlay.outline.Send(setFrame, local)
		}
	}
}

func (p *regionPicker) event(event objc.ID) objc.ID {
	kind := objc.Send[uint](event, objc.RegisterName("type"))
	window := event.Send(objc.RegisterName("window"))
	inside := slices.ContainsFunc(p.overlays, func(o regionOverlay) bool { return window == o.panel })
	if p.finished || (!inside && !(p.dragging && (kind == regionEventLeftDragged || kind == regionEventLeftUp))) {
		return event
	}
	switch kind {
	case regionEventKeyDown:
		if objc.Send[uint16](event, objc.RegisterName("keyCode")) == regionKeyEscape {
			p.finish(regionRect{})
		}
	case regionEventRightDown:
		p.finish(regionRect{})
	case regionEventCursorUpdate, regionEventMouseMoved:
		p.cursor.Send(objc.RegisterName("set"))
	case regionEventLeftDown:
		p.anchor = regionEventPoint(event, window)
		p.dragging = true
	case regionEventLeftDragged:
		if p.dragging {
			p.redraw(regionRectBetween(p.anchor, regionEventPoint(event, window)))
		}
	case regionEventLeftUp:
		if p.dragging {
			p.finish(regionRectBetween(p.anchor, regionEventPoint(event, window)))
		}
	}
	return 0 // Do not pass the selection gesture or Esc to the rest of the app.
}

func regionEventPoint(event, window objc.ID) regionPoint {
	if window == 0 {
		return objc.Send[regionPoint](regionClass("NSEvent"), objc.RegisterName("mouseLocation"))
	}
	local := objc.Send[regionPoint](event, objc.RegisterName("locationInWindow"))
	return objc.Send[regionPoint](window, objc.RegisterName("convertPointToScreen:"), local)
}

func (p *regionPicker) finish(selection regionRect) {
	if p.finished {
		return
	}
	p.finished = true
	center := regionClass("NSNotificationCenter").Send(objc.RegisterName("defaultCenter"))
	for _, observer := range p.observers {
		center.Send(objc.RegisterName("removeObserver:"), observer)
	}
	if p.monitor != 0 {
		regionClass("NSEvent").Send(objc.RegisterName("removeMonitor:"), p.monitor)
	}
	if p.cursor != 0 {
		p.cursor.Send(objc.RegisterName("pop"))
	}
	for _, overlay := range p.overlays {
		overlay.panel.Send(objc.RegisterName("close"))
		releaseRegionObject(overlay.panel)
	}
	p.overlays = nil
	p.result <- selection
}
