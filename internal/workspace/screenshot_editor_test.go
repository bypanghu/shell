package workspace

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The native-popup model is exercised without triggering actual screen permission.
func TestScreenshotMenu(t *testing.T) {
	var w workspace
	state := &w.shots
	var calls []bool
	var afterMenu func()
	schedule := func(delay time.Duration, next func()) func() {
		if delay != 250*time.Millisecond {
			t.Fatalf("capture delay %s", delay)
		}
		afterMenu = next
		return func() { afterMenu = nil }
	}
	capture := func(region bool) {
		w.takeScreenshotWithPermission(region, func() error {
			calls = append(calls, region)
			return errors.New("screen recording denied")
		})
	}
	app := ui.NewTester(func(c *ui.Context) {
		drawScreenshotMenu(c, "", "", func(region bool) { state.queueCapture(region, schedule, capture) })
	}, 250, 100)
	for i, item := range []string{"区域截图", "全屏截图（主显示器）"} {
		if err := app.Click("截图菜单"); err != nil {
			t.Fatal(err)
		}
		if got := app.Menu(); !reflect.DeepEqual(got, []string{"区域截图", "全屏截图（主显示器）"}) {
			t.Fatalf("menu: %v", got)
		}
		if err := app.ChooseMenuItem(item); err != nil {
			t.Fatal(err)
		}
		if len(calls) != i || state.pending == nil {
			t.Fatal("capture must be queued, not started while the popup is open")
		}
		app.CloseMenu()
		afterMenu()
	}
	if !reflect.DeepEqual(calls, []bool{true, false}) {
		t.Fatalf("capture modes: %v", calls)
	}
	if !reflect.DeepEqual(w.messages, []string{"screen recording denied", "screen recording denied"}) || state.cancel != nil {
		t.Fatal("permission denial was not reported or capture remained busy")
	}
	if state.pending != nil {
		t.Fatal("capture timer not cleared")
	}
	state.queueCapture(true, schedule, capture)
	late := afterMenu
	w.closeScreenshots()
	if afterMenu != nil {
		t.Fatal("capture not canceled on close")
	}
	// A timer callback already dispatched to the UI must also do nothing.
	late()
	if len(calls) != 2 {
		t.Fatal("capture started after closing")
	}

}

// Exercise the editor without requesting access to the desktop or changing the clipboard.
func TestScreenshotEditor(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 600, 300))
	for y := range 300 {
		for x := range 600 {
			img.SetRGBA(x, y, color.RGBA{uint8(x % 2 * 120), uint8(y / 2), 80, 255})
		}
	}
	e := newShotEditor(img)
	var copied, saved []byte
	e.deliver = func(b []byte, copyImage bool) (bool, error) {
		if copyImage {
			copied = b
		} else {
			saved = b
		}
		return true, nil
	}
	closed := false
	e.closeWindow = func() { closed = true }
	app := ui.NewTester(e.view, 720, 520)
	click := func(label string) {
		t.Helper()
		if err := app.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	find := func(label string) ui.Rect {
		t.Helper()
		r, ok := app.Find(label)
		if !ok {
			t.Fatalf("missing %q (status %q)", label, e.status)
		}
		return r
	}
	drag := func(tool string, x, y, dx, dy float32) {
		t.Helper()
		click(tool)
		r := find("截图画布")
		x, y = r.X+r.W/2+x, r.Y+r.H/2+y
		app.Press(x, y)
		app.Move(x+dx, y+dy)
		app.Release(x+dx, y+dy)
	}
	drag("裁切", 240, 120, -480, -240)
	if got := e.doc.bounds(); got.Dx() != 480 || got.Dy() != 240 {
		t.Fatalf("crop bounds: %v", got)
	}
	app.Key(ui.Cmd, ui.KeyZ)
	if got := e.doc.bounds(); got.Dx() != 600 || got.Dy() != 300 {
		t.Fatalf("undo crop bounds: %v", got)
	}
	app.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if got := e.doc.bounds(); got.Dx() != 480 || got.Dy() != 240 {
		t.Fatalf("redo crop bounds: %v", got)
	}
	drag("遮盖", -200, -80, 60, 40)
	drag("模糊", -110, -80, 80, 50)
	click("箭头")
	for i, label := range []string{"细", "中", "粗"} {
		click(label)
		if e.weight != i {
			t.Fatalf("stroke button %q selected weight %d, want %d", label, e.weight, i)
		}
	}
	drag("箭头", -150, 60, 140, -50)
	click("文字")
	click("截图画布")
	find("添加文字")
	app.Type("截图测试")
	click("添加")
	click("复制图片")
	if !closed || e.status != "已复制图片" {
		t.Fatalf("copy button: closed=%v status=%q", closed, e.status)
	}
	closed = false
	app.Key(ui.Cmd, ui.KeyS)
	if closed || e.status != "已保存 PNG" {
		t.Fatalf("save shortcut: closed=%v status=%q", closed, e.status)
	}
	click("保存 PNG…")
	if !closed || e.status != "已保存 PNG" {
		t.Fatalf("save button: closed=%v status=%q", closed, e.status)
	}
	closed = false
	if !bytes.Equal(copied, saved) {
		t.Fatal("save and copy encoded different images")
	}
	out, err := png.Decode(bytes.NewReader(copied))
	if err != nil {
		t.Fatal(err)
	}
	if out.Bounds() != image.Rect(0, 0, 480, 240) {
		t.Fatal(out.Bounds())
	}
	pixel := func(x, y int) color.RGBA { return color.RGBAModel.Convert(out.At(x, y)).(color.RGBA) }
	if got := pixel(5, 10); got != img.RGBAAt(65, 40) {
		t.Errorf("crop offset: %v", got)
	}
	if got := pixel(55, 55); got != (color.RGBA{A: 255}) {
		t.Errorf("cover: %v", got)
	}
	if got := pixel(155, 65); got.R < 50 || got.R > 70 {
		t.Errorf("blur: %v", got)
	}
	for _, area := range []image.Rectangle{image.Rect(90, 130, 232, 182), image.Rect(240, 120, 340, 152)} {
		found := false
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				if pixel(x, y).R > 180 {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("missing annotation in %v", area)
		}
	}
	copied = nil
	app.Key(0, ui.KeyEnter)
	if !closed || len(copied) == 0 {
		t.Fatalf("Enter did not copy and close: closed=%v len=%d", closed, len(copied))
	}
	closed = false
	e.deliver = func(_ []byte, copyImage bool) (bool, error) {
		if copyImage {
			return false, errors.New("clipboard unavailable")
		}
		return false, nil // canceled save dialog
	}
	click("保存 PNG…")
	if closed || e.busy {
		t.Fatal("canceling save did not leave the editor open and ready")
	}
	click("复制图片")
	if closed || e.busy || e.status != "处理失败：clipboard unavailable" {
		t.Fatalf("failed copy: closed=%v busy=%v status=%q", closed, e.busy, e.status)
	}
	app.Key(0, ui.KeyEscape)
	if !closed {
		t.Fatal("Esc did not close editor")
	}
}
