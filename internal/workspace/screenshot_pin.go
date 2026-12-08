package workspace

import (
	"fmt"
	"image"
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const minPinOpacity = 20

// bounds are screen points; the bitmap retains the original Retina pixels.
// Pins have no parent so they stay visible even when the terminal is hidden.
func (w *workspace) pinScreenshot(img *image.RGBA, bounds mygo.Rectangle) {
	if w.closed || w.shots.closed || img == nil || img.Bounds().Empty() || bounds.Width < 1 || bounds.Height < 1 {
		return
	}
	pin := &screenshotPin{bitmap: ui.NewBitmap(img), opacity: 100, original: image.Pt(bounds.Width, bounds.Height), scale: 1}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: "置顶截图", Frameless: true, Panel: true, Transparent: true, DisableResize: true, DisableShadow: true, Hidden: true,
		Position: &mygo.Point{X: bounds.X, Y: bounds.Y}, Width: bounds.Width, Height: bounds.Height,
		Content: ui.View(func(c *ui.Context) { w.themeFrame(c); pin.view(c) }),
	})
	pin.window = win
	if w.shots.pins == nil {
		w.shots.pins = make(map[*mygo.Window]struct{})
	}
	w.shots.pins[win] = struct{}{}
	win.OnClosed(func() { delete(w.shots.pins, win); pin.bitmap = nil; pin.window = nil })
	win.ShowInactive()
}

type pinWindow interface {
	Bounds() mygo.Rectangle
	SetBounds(mygo.Rectangle)
	Close()
}

type screenshotPin struct {
	bitmap   *ui.Bitmap
	opacity  float64     // 20–100%; affects the image only, not the controls
	original image.Point // original window size in screen points, not Retina pixels
	scale    float64
	window   pinWindow
}

// Keep the point under the mouse fixed even after the pin has been dragged.
func (p *screenshotPin) zoom(ev ui.InputEvent) bool {
	var factor float64
	switch {
	case ev.Kind == ui.InputScroll && ev.DY != 0:
		factor = math.Exp(-float64(ev.DY) * 0.005)
	case ev.Kind == ui.InputZoom && ev.Scale > 0:
		factor = float64(ev.Scale)
	default:
		return false
	}
	p.scale = max(0.25, min(4, p.scale*factor))
	b := p.window.Bounds()
	width := max(1, int(math.Round(float64(p.original.X)*p.scale)))
	height := max(1, int(math.Round(float64(p.original.Y)*p.scale)))
	if width != b.Width || height != b.Height {
		b.X += int(math.Round(float64(ev.X) * (1 - float64(width)/float64(max(1, b.Width)))))
		b.Y += int(math.Round(float64(ev.Y) * (1 - float64(height)/float64(max(1, b.Height)))))
		b.Width, b.Height = width, height
		p.window.SetBounds(b)
	}
	return true
}

func (p *screenshotPin) view(c *ui.Context) {
	c.Root().Background(ui.Transparent)
	if p.bitmap == nil {
		return
	}
	if c.Shortcut(0, ui.KeyEscape) || c.Shortcut(ui.Cmd, ui.KeyW) {
		p.window.Close()
		return
	}
	root := ui.Box(c).Fill().Clip().HandleInput(p.zoom)
	_, _, over := root.PointerPosition()
	width, height := c.Size()
	root.Children(func() {
		picture := ui.Image(c, p.bitmap).Fill().Fit(ui.Contain).Opacity(float32(p.opacity / 100)).DragWindow().Label("置顶截图").Tooltip("拖动移动 · 滚轮缩放 · Esc 关闭")
		picture.ContextMenu(func(m *ui.Menu) {
			for _, v := range []int{20, 40, 60, 80, 100} {
				if m.Item(fmt.Sprintf("不透明度 %d%%", v)).Checked(math.Round(p.opacity) == float64(v)).Chosen() {
					p.opacity = float64(v)
				}
			}
			m.Separator()
			if m.Item("关闭贴图").Chosen() {
				p.window.Close()
			}
		})
		if !over {
			return
		}
		if width >= 20 && height >= 20 {
			pinCloseButton(c, p.window.Close)
		}
		// Tiny crops keep their original footprint; their context menu still
		// provides opacity controls without covering the image with a slider.
		if width >= 145 && height >= 36 {
			ui.Row(c).Absolute().Top(4).Right(4).Height(28).Padding(0, 5).Gap(4).AlignItems(ui.Center).Radius(appCornerRadius).Background(panelSurface(c)).Children(func() {
				ui.Slider(c, &p.opacity, minPinOpacity, 100).Width(64).Label("截图不透明度").Tooltip("不透明度")
				ui.Textf(c, "%.0f%%", p.opacity).FontSize(11).Width(32).SingleLine()
			})
		}
	})
}

// A traffic-light close control without adding a title bar to the screenshot.
func pinCloseButton(c *ui.Context, close func()) {
	button := ui.ButtonBase(c).Absolute().Top(0).Left(0).Size(20, 20).Label("关闭贴图").Tooltip("关闭贴图").OnClick(close)
	showCross, pressed := button.Hovered() || button.Focused(), button.Pressed()
	button.Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X+r.W/2, r.Y+r.H/2
		circle := ui.Rect{X: x - 6, Y: y - 6, W: 12, H: 12}
		fill := ui.RGB(255, 95, 87)
		if pressed {
			fill = ui.RGB(218, 75, 69)
		}
		p.Fill(circle, fill, 6)
		p.Stroke(circle, ui.RGB(226, 69, 61), 6, 0.75)
		if showCross {
			ink := ui.RGB(108, 28, 24)
			p.Line(x-2.3, y-2.3, x+2.3, y+2.3, 1.2, ink)
			p.Line(x-2.3, y+2.3, x+2.3, y-2.3, 1.2, ink)
		}
	})
}
