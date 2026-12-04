package workspace

import (
	"image"
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestScreenshotAnnotationEditing(t *testing.T) {
	e := newShotEditor(image.NewRGBA(image.Rect(0, 0, 360, 200)))
	app := ui.NewTester(e.view, 720, 520)
	click := func(label string) {
		t.Helper()
		if err := app.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	point := func(x, y int) (float32, float32) {
		t.Helper()
		r, ok := app.Find("截图画布")
		if !ok {
			t.Fatal("missing canvas")
		}
		p := fitShot(r, e.doc.bounds()).point(image.Pt(x, y))
		return r.X + p[0], r.Y + p[1]
	}
	drag := func(x1, y1, x2, y2 int) {
		x, y := point(x1, y1)
		x2p, y2p := point(x2, y2)
		app.Press(x, y)
		app.Move(x2p, y2p)
		app.Release(x2p, y2p)
	}
	click("直线")
	drag(20, 20, 100, 20)
	click("方框")
	drag(40, 10, 110, 70)
	app.Key(0, ui.KeyV)
	if e.tool != shotSelect {
		t.Fatalf("V didn't enter selection mode: %s", e.tool)
	}
	// The box is above the line but only its border is hit-testable.
	drag(65, 20, 85, 55)
	m, ok := e.selectedAnnotation()
	if !ok || m.tool != shotLine || m.from != image.Pt(40, 55) || e.doc.cursor != 3 {
		t.Fatalf("expected one line move; selection=%+v, history=%d", m, e.doc.cursor)
	}
	app.Key(ui.Cmd, ui.KeyZ)
	m, _ = e.selectedAnnotation()
	if m.from != image.Pt(20, 20) {
		t.Fatalf("undo move: %+v", m)
	}
	app.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	click("蓝色")
	m, _ = e.selectedAnnotation()
	if m.from != image.Pt(40, 55) || m.color != ui.Hex("#2563eb") {
		t.Fatalf("redo and recolor: %+v", m)
	}
	app.Key(0, ui.KeyDelete)
	if _, ok := e.selectedAnnotation(); ok || len(e.doc.current().layers) != 1 {
		t.Fatal("Delete did not remove the selected object")
	}
	app.Key(ui.Cmd, ui.KeyZ)
	if m, ok := e.selectedAnnotation(); !ok || m.color != ui.Hex("#2563eb") {
		t.Fatalf("undo delete didn't restore recolored line: %+v", m)
	}
	app.Key(ui.Cmd, ui.KeyZ)
	if m, _ := e.selectedAnnotation(); m.color == ui.Hex("#2563eb") {
		t.Fatal("recolor was not undoable")
	}
	click("文字")
	x, y := point(150, 90)
	app.ClickAt(x, y)
	app.Type("Original")
	click("添加")
	if len(e.doc.history) != e.doc.cursor {
		t.Fatal("new edit after undo retained the redo branch")
	}
	click("选择")
	x, y = point(156, 99)
	app.ClickAt(x, y)
	app.ClickAt(x, y)
	if !e.typing || e.textValue != "Original" {
		t.Fatalf("double click didn't open existing text: typing %v, text %q", e.typing, e.textValue)
	}
	app.Key(ui.Cmd, ui.KeyA)
	app.Type("Revised")
	click("应用")
	if m, _ := e.selectedAnnotation(); m.text != "Revised" || len(e.doc.current().layers) != 3 {
		t.Fatalf("text was not replaced in place: %+v", m)
	}
	app.Key(ui.Cmd, ui.KeyZ)
	if m, _ := e.selectedAnnotation(); m.text != "Original" {
		t.Fatalf("undo text edit: %+v", m)
	}
	app.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if m, _ := e.selectedAnnotation(); m.text != "Revised" {
		t.Fatalf("redo text edit: %+v", m)
	}
}

func TestScreenshotBlurRecomposesAfterAnnotationEdits(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 100, 60))
	for y := range 60 {
		for x := range 100 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(40 + 2*x), G: 190, B: 90, A: 255})
		}
	}
	e := newShotEditor(img)
	e.commit(shotEdit{tool: shotCover, from: image.Pt(5, 5), to: image.Pt(14, 25)})
	e.commit(shotEdit{tool: shotBlur, from: image.Pt(2, 2), to: image.Pt(27, 32), width: 3})
	e.commit(shotEdit{tool: shotBlur, from: image.Pt(22, 5), to: image.Pt(92, 30), width: 3})
	cover, blur := e.doc.current().layers[0], e.doc.current().layers[1]
	pixel := func(x, y int) color.RGBA {
		return color.RGBAModel.Convert(e.doc.render(img.Bounds()).At(x, y)).(color.RGBA)
	}
	black := color.RGBA{A: 255}
	if got := pixel(5, 9); got != black {
		t.Fatalf("later blur weakened a cover edge: %v", got)
	}
	before, beforeNested := pixel(16, 15), pixel(23, 15)
	if before.G >= 185 {
		t.Fatalf("blur did not sample earlier cover: %v", before)
	}
	e.commit(*cover.translate(image.Pt(60, 0)))
	if got := pixel(16, 15); got.G != 190 {
		t.Fatalf("moved cover persisted in blur pixels: %v", got)
	}
	if got := pixel(65, 10); got != black {
		t.Fatalf("moved cover not restored in overlapping blur: %v", got)
	}
	if got := pixel(23, 15); got.G != 190 {
		t.Fatalf("dependent blur used the original patch: before %v, after %v", beforeNested, got)
	}
	e.step(-1)
	if pixel(16, 15) != before || pixel(23, 15) != beforeNested {
		t.Fatal("undo did not restore both patches")
	}
	e.step(1)
	e.commit(*blur.translate(image.Pt(35, 0)))
	if got := pixel(42, 16); got.R < 110 || got.G != 190 {
		t.Fatalf("moved blur reused pixels from its original location: %v", got)
	}
	e.selected = cover.id
	e.deleteAnnotation()
	if got := pixel(65, 10); got.G != 190 || got.R < 145 {
		t.Fatalf("deleted cover persisted in composed blur: %v", got)
	}
	e.commit(shotEdit{tool: shotCrop, from: image.Pt(54, 6), to: image.Pt(85, 35)})
	if r := e.doc.blurs[blur.id].region; r != image.Rect(54, 6, 62, 32) {
		t.Fatalf("blur patch samples outside active crop: %v", r)
	}
}
