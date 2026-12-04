package workspace

import (
	"image"
	"image/color"

	"github.com/egoist/mygo/ui"
)

// A picker gesture can produce many intermediate colors. Only Apply changes
// the drawing color and commits a single edit to the selected annotation.
type shotColorPicker struct {
	choosingColor bool
	samplingColor bool
	pendingColor  ui.Color
	colorZoom     dialogZoom
}

func (e *shotEditor) pickColor() {
	if e.busy || e.typing || e.discarding || e.choosingColor || e.samplingColor || e.drag != nil || e.draft != nil {
		return
	}
	e.pendingColor = e.ink
	if m, ok := e.selectedAnnotation(); ok && m.tool != shotBlur && m.tool != shotCover {
		e.pendingColor = m.color
	}
	e.choosingColor = true
	e.colorZoom = dialogZoom{}
}

func (e *shotEditor) cancelSampling() { e.samplingColor = false }

func (e *shotEditor) sampleColorPointer(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputPointerUp || ev.Button != 0 {
		return true
	}
	b := e.doc.bounds()
	v := fitShot(e.size, b)
	x, y := ev.X-v.left, ev.Y-v.top
	if v.scale <= 0 || x < 0 || y < 0 {
		return true
	}
	pt := b.Min.Add(image.Pt(int(x/v.scale), int(y/v.scale)))
	if !pt.In(b) {
		return true
	}
	// Read the annotated document, not the viewport with selection handles,
	// scaled preview pixels or crop mask. Return to the picker for its HEX.
	tile := e.doc.renderLayers(image.Rectangle{Min: pt, Max: pt.Add(image.Pt(1, 1))}, e.doc.current().layers, e.bitmaps)
	rgb := color.NRGBAModel.Convert(tile.At(tile.Bounds().Min.X, tile.Bounds().Min.Y)).(color.NRGBA)
	e.pendingColor = ui.Color{R: rgb.R, G: rgb.G, B: rgb.B, A: rgb.A}
	e.samplingColor, e.choosingColor = false, true
	e.colorZoom = zoomFromPoint(e.canvasOrigin.X+ev.X, e.canvasOrigin.Y+ev.Y)
	return true
}

func (e *shotEditor) colorDialog(c *ui.Context) {
	const title = "选择标注色号"
	closePicker := func() { e.choosingColor = false }
	zoomDialog(c, &e.colorZoom, zoomDialogOptions{title: title, width: 304, height: 426, outside: true, close: closePicker}, func(panel ui.Element) {
		panel.Padding(16).Gap(10)
		ui.Text(c, title).Role(ui.RoleHeading).Bold()
		ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
			ui.ColorPicker(c, &e.pendingColor).WidthPercent(100)
		})
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Button(c, "从图取色").OnClick(func() {
				closePicker()
				e.samplingColor = true
				e.status = ""
			})
			ui.Spacer(c)
			ui.Button(c, "取消").OnClick(closePicker)
			ui.PrimaryButton(c, "应用色号").OnClick(func() {
				closePicker()
				e.setAnnotationColor(e.pendingColor)
			})
		})
	})
}
