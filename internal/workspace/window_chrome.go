package workspace

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

// WindowChromeHeight is the height of the workspace's custom title bar.
const WindowChromeHeight core.Points = 52

// macControlSize is the macOS traffic-light control: a circle this wide,
// with the 12pt colored dot in its center and the rest as hit area.
const macControlSize core.Points = 24

// Only the empty part of the header drags: clicks on neighboring controls
// and tabs remain ordinary app input. The platform supplies native dragging
// and the system's title-bar double-click behavior.
func windowDragArea(_ *core.Scope) core.Node {
	return core.View{
		TestID:  "window-drag-area",
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOn},
		Style:   core.Style{FlexGrow: 1, FlexShrink: 1, AlignSelf: core.AlignStretch, MinWidth: core.Pt(0)},
	}
}

type windowControl struct {
	id, label string
	fill      core.Color
	icon      func() *core.SVG
	press     func(core.PressEvent)
}

func windowControls(cx *core.Scope) core.Node {
	os := cx.Env().OS()
	if os != core.OSMacOS && os != core.OSWindows && os != core.OSLinux {
		return nil
	}
	mac := os == core.OSMacOS
	closeControl := windowControl{
		id: "window-close", label: "关闭窗口", fill: core.RGB(0xff5f57), icon: lucide.X,
		press: func(core.PressEvent) { desktop.CloseWindow(cx) },
	}
	minimize := windowControl{
		id: "window-minimize", label: "最小化窗口", fill: core.RGB(0xfebc2e), icon: lucide.Minus,
		press: func(core.PressEvent) { desktop.MinimizeWindow(cx) },
	}
	resize := windowControl{
		id: "window-resize", fill: core.RGB(0x28c840),
		press: func(e core.PressEvent) {
			if desktop.FullScreen(cx) || mac != e.Modifiers.Alt {
				desktop.ToggleFullScreen(cx)
			} else {
				desktop.ToggleMaximize(cx)
			}
		},
	}
	controls := []windowControl{minimize, resize, closeControl}
	if mac {
		controls = []windowControl{closeControl, minimize, resize}
	}
	showSymbols := core.NewSignal(cx, false)
	children := make([]core.Node, 0, len(controls))
	for _, control := range controls {
		children = append(children, windowControlButton(cx, control, mac, showSymbols.Get))
	}
	return core.View{
		TestID:       "window-controls",
		Desktop:      core.DesktopViewProps{WindowDrag: core.WindowDragOff},
		Style:        core.Style{Direction: core.Row, AlignItems: core.AlignCenter, FlexShrink: 0},
		OnMouseEnter: func(core.MouseEvent) { showSymbols.Set(true) },
		OnMouseLeave: func(core.MouseEvent) { showSymbols.Set(false) },
		Children:     children,
	}
}

func windowControlButton(cx *core.Scope, control windowControl, mac bool, hovered func() bool) core.Node {
	focused := core.NewSignal(cx, false)
	label := func() string {
		switch {
		case control.label != "":
			return control.label
		case desktop.FullScreen(cx):
			return "退出全屏"
		case mac:
			return "进入全屏"
		case desktop.Maximized(cx):
			return "还原窗口大小"
		default:
			return "最大化窗口"
		}
	}
	hint := func() string {
		if control.icon != nil || desktop.FullScreen(cx) {
			return ""
		}
		if mac {
			return "按住 Option 点击以缩放窗口"
		}
		return "按住 Alt 点击以进入全屏"
	}
	icon := func() *core.SVG {
		switch {
		case control.icon != nil:
			return control.icon()
		case desktop.FullScreen(cx):
			return lucide.Minimize2()
		case mac:
			return lucide.Maximize2()
		case desktop.Maximized(cx):
			return lucide.Copy()
		default:
			return lucide.Square()
		}
	}
	tooltip := chromeTip(cx, "", func() string {
		if h := hint(); h != "" {
			return label() + " · " + h
		}
		return label()
	})
	style := core.Style{Width: core.Pt(30), Height: core.Pt(30), CornerRadius: appCornerRadius,
		AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, FlexShrink: 0}
	styleFunc := paint(cx, func(p palette) core.Style {
		return core.Style{
			Hover:        &core.Style{Background: p.control},
			Active:       &core.Style{Background: p.selected},
			FocusVisible: ui.FocusRing(cx, 0),
		}
	})
	var glyph core.Node = ui.IconOf(icon, 14, func() core.Color { return paletteFor(cx).ink })
	if mac {
		// The control is the circle itself, not a rounded rectangle with a
		// dot on it: every state it paints (hover, press, focus) then stays
		// round, where a 21x28 tile showed its corners when pressed.
		style.Width, style.Height, style.CornerRadius = core.Pt(macControlSize), core.Pt(macControlSize), macControlSize/2
		glyph = core.View{
			Style: core.Style{Width: core.Pt(12), Height: core.Pt(12), CornerRadius: 6, Background: control.fill,
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter},
			Children: []core.Node{core.Icon{
				SVGFunc: icon,
				Style:   core.Style{Width: core.Pt(9), Height: core.Pt(9), Color: core.RGB(0x262626)},
				StyleFunc: func() core.Style {
					if hovered() || focused.Get() {
						return core.Style{}
					}
					return core.Style{Opacity: core.Alpha(0)}
				},
			}},
		}
	}
	return core.View{
		TestID: control.id, Role: core.RoleButton, LabelFunc: label, HintFunc: hint, Tooltip: tooltip, OnPress: control.press,
		Desktop: core.DesktopViewProps{WindowDrag: core.WindowDragOff}, Style: style, StyleFunc: styleFunc,
		OnFocus: func() { focused.Set(true) }, OnBlur: func() { focused.Set(false) },
		Children: []core.Node{glyph},
	}
}
