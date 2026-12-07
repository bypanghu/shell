package workspace

import (
	"errors"
	"slices"
	"sync"

	"github.com/ebitengine/purego/objc"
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
	regionCollectionBehavior     = regionCanJoinAllSpaces | regionTransient | regionIgnoresCycle | regionFullScreenAuxiliary | regionCanJoinAllApplications
	regionNoWindowAnimation      = 2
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
	regionPixelHUD
	overlays   []regionOverlay
	selectRect func(regionRect)
	dismiss    func()
	monitor    objc.ID
	keyWatcher objc.ID
	cursor     objc.ID
	anchor     regionPoint
	dragging   bool
	selected   bool
}

func (p *regionPicker) prepare(snapshots []regionSnapshot) error {
	cls, err := loadRegionPanelClass()
	if err != nil {
		return err
	}
	colors := regionClass("NSColor")
	shade := colors.Send(objc.RegisterName("colorWithSRGBRed:green:blue:alpha:"), regionMaskGray, regionMaskGray, regionMaskGray, regionMaskOpacity).Send(objc.RegisterName("CGColor"))
	accent := colors.Send(objc.RegisterName("controlAccentColor")).Send(objc.RegisterName("CGColor"))
	for _, snapshot := range snapshots {
		overlay, err := p.makeRegionOverlay(objc.ID(cls), snapshot, shade, accent)
		if err != nil {
			return err
		}
		p.overlays = append(p.overlays, overlay)
	}
	return nil
}

func (p *regionPicker) present(initial regionRect) error {
	nsevent := regionClass("NSEvent")
	mouse := objc.Send[regionPoint](nsevent, objc.RegisterName("mouseLocation"))
	keyPanel := p.overlays[0].panel
	for _, overlay := range p.overlays {
		if overlay.frame.contains(mouse) {
			keyPanel = overlay.panel
			break
		}
	}
	p.redraw(initial)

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
	keyPanel.Send(objc.RegisterName("makeKeyWindow"))
	if !objc.Send[bool](keyPanel, objc.RegisterName("isKeyWindow")) {
		return errors.New("无法聚焦区域截图窗口")
	}
	// The frozen backdrops relinquish keyboard ownership only on edit handoff.
	p.keyWatcher = observeRegionNotification(notificationCenter(), "NSWindowDidResignKeyNotification", keyPanel, p.dismiss)
	if initial.empty() {
		p.cursor = regionClass("NSCursor").Send(objc.RegisterName("crosshairCursor"))
		p.cursor.Send(objc.RegisterName("push"))
		p.updatePixel(mouse)
	}
	return nil
}

func (p *regionPicker) makeRegionOverlay(cls objc.ID, snapshot regionSnapshot, shade, accent objc.ID) (regionOverlay, error) {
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
	configureRegionPanel(panel, regionScreenSaverLevel)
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
	p.addPixelOverlay(imageLayer, frame, snapshot.scale, snapshot.pixels)
	return overlay, nil
}

func configureRegionPanel(panel objc.ID, level int) {
	panel.Send(objc.RegisterName("setAnimationBehavior:"), regionNoWindowAnimation)
	panel.Send(objc.RegisterName("setLevel:"), level)
	panel.Send(objc.RegisterName("setCollectionBehavior:"), uint(regionCollectionBehavior))
}

func notificationCenter() objc.ID {
	return regionClass("NSNotificationCenter").Send(objc.RegisterName("defaultCenter"))
}

func observeRegionNotification(center objc.ID, name string, object objc.ID, action func()) objc.ID {
	callback := objc.NewBlock(func(_ objc.Block, _ objc.ID) { action() })
	defer callback.Release()
	return center.Send(objc.RegisterName("addObserverForName:object:queue:usingBlock:"), regionString(name), object, objc.ID(0), callback)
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
	if !inside && !(p.dragging && (kind == regionEventLeftDragged || kind == regionEventLeftUp)) {
		return event
	}
	switch kind {
	case regionEventKeyDown:
		switch objc.Send[uint16](event, objc.RegisterName("keyCode")) {
		case regionKeyEscape:
			p.dismiss()
		case regionKeyH:
			if !p.selected {
				p.copyPixel(event)
			}
		}
	case regionEventRightDown:
		p.dismiss()
	case regionEventCursorUpdate, regionEventMouseMoved:
		if !p.selected {
			p.cursor.Send(objc.RegisterName("set"))
			p.updatePixel(regionEventPoint(event, window))
		}
	case regionEventLeftDown:
		if !p.selected {
			p.anchor = regionEventPoint(event, window)
			p.dragging = true
			p.updatePixel(p.anchor)
		}
	case regionEventLeftDragged:
		if p.dragging {
			pos := regionEventPoint(event, window)
			p.redraw(regionRectBetween(p.anchor, pos))
			p.updatePixel(pos)
		}
	case regionEventLeftUp:
		if p.dragging {
			p.confirm(regionRectBetween(p.anchor, regionEventPoint(event, window)))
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

func (p *regionPicker) confirm(selection regionRect) {
	if p.selected {
		return
	}
	if selection.empty() {
		p.dismiss()
		return
	}
	p.selected, p.dragging = true, false
	p.redraw(selection)
	p.hidePixel()
	p.releaseCursor()
	p.selectRect(selection)
}

func (p *regionPicker) releaseCursor() {
	if p.cursor != 0 {
		p.cursor.Send(objc.RegisterName("pop"))
		p.cursor = 0
	}
}

// Remove picker-specific input before giving a MyGo window focus. The frozen
// panels themselves stay on screen until the whole editor session ends.
func (p *regionPicker) releaseInput() {
	if p.keyWatcher != 0 {
		notificationCenter().Send(objc.RegisterName("removeObserver:"), p.keyWatcher)
		p.keyWatcher = 0
	}
	if p.monitor != 0 {
		regionClass("NSEvent").Send(objc.RegisterName("removeMonitor:"), p.monitor)
		p.monitor = 0
	}
	p.releaseCursor()
}

func (p *regionPicker) close() {
	p.releaseInput()
	p.clearPixel()
	for _, overlay := range p.overlays {
		overlay.panel.Send(objc.RegisterName("close"))
		releaseRegionObject(overlay.panel)
	}
	p.overlays = nil
	p.selectRect, p.dismiss = nil, nil
}
