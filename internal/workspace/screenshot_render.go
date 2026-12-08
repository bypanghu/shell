package workspace

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Render in pixel space with the same painter as preview. Bound the size of
// each intermediate raster image while preserving the original DPI/dimensions.
func (s *shotDocument) render(r image.Rectangle) image.Image {
	layers := s.current().layers
	if len(layers) == 0 {
		return s.original.SubImage(r)
	}
	return s.renderLayers(r, layers, s.bitmaps())
}

func (s *shotDocument) renderLayers(r image.Rectangle, layers []*shotEdit, b shotBitmaps) image.Image {
	if len(layers) == 0 || r.Empty() {
		return s.original.SubImage(r)
	}
	const limit = 16 << 20
	rows := max(1, limit/r.Dx())
	var joined *image.RGBA
	for y := r.Min.Y; y < r.Max.Y; y += rows {
		tile := image.Rect(r.Min.X, y, r.Max.X, min(y+rows, r.Max.Y))
		img := ui.Render(func(c *ui.Context) {
			ui.Box(c).Size(float32(tile.Dx()), float32(tile.Dy())).Draw(func(p *ui.Painter, _ ui.Rect) {
				v := shotViewport{bounds: tile, scale: 1}
				p.Clip(v.rect(tile), 0, func() { s.drawLayers(p, v, layers, nil, b) })
			})
		}, tile.Dx(), tile.Dy(), 1)
		if tile == r {
			return img
		}
		if joined == nil {
			joined = image.NewRGBA(image.Rectangle{Max: r.Size()})
		}
		draw.Draw(joined, tile.Sub(r.Min), img, img.Bounds().Min, draw.Src)
	}
	return joined
}

func (e *shotEditor) job(work func() func()) {
	// Headless UI exercises exactly the same raster/PNG path, with native
	// destinations replaced. A native window keeps expensive work off main.
	if e.win == nil {
		work()()
		return
	}
	win := e.win
	go func() {
		finish := work()
		mygo.RunOnMain(func() {
			if !win.IsDestroyed() {
				finish()
				if !win.IsDestroyed() {
					win.Invalidate()
				}
			}
		})
	}()
}

func (e *shotEditor) canExport() bool {
	return !e.busy && e.draft == nil && e.drag == nil && !e.choosingColor && !e.samplingColor && !e.discarding && e.deliver != nil
}

func (e *shotEditor) export(copyImage bool) {
	e.exportWithClose(copyImage, false)
}

func (e *shotEditor) exportAndClose(copyImage bool) {
	e.exportWithClose(copyImage, true)
}

func (e *shotEditor) exportWithClose(copyImage, closeAfter bool) {
	if !e.canExport() {
		return
	}
	e.busy = true
	e.status = "正在生成 PNG…"
	doc := e.doc // while busy, history is immutable
	deliver := e.deliver
	output := config.DefaultScreenshotOutput()
	if e.outputOptions != nil {
		output = e.outputOptions() // snapshot the saved settings on the UI thread
	}
	e.job(func() func() {
		var buf bytes.Buffer
		err := png.Encode(&buf, prepareScreenshotPNG(doc.render(doc.bounds()), output))
		saved := false
		if err == nil {
			saved, err = deliver(buf.Bytes(), copyImage)
		}
		return func() {
			status := ""
			if saved && err == nil {
				e.exported = doc.cursor
				if copyImage {
					status = "已复制图片"
				} else {
					status = "已保存 PNG"
				}
			}
			e.finish(status, err)
			if closeAfter && saved && err == nil && e.closeWindow != nil {
				e.closeWindow()
			}
		}
	})
}

func (e *shotEditor) deliverPNG(png []byte, copyImage bool) (bool, error) {
	if e.win.IsDestroyed() {
		return false, nil
	}
	if copyImage {
		err := mygo.Clipboard.Write(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, png))))
		return err == nil, err
	}
	mygo.RunOnMain(func() {
		if !e.win.IsDestroyed() {
			e.status = "选择保存位置…"
			e.win.Invalidate()
		}
	})
	if e.win.IsDestroyed() {
		return false, nil
	}
	defaultPath := time.Now().Format("截图-20060102-150405.png")
	if home, err := os.UserHomeDir(); err == nil {
		defaultPath = filepath.Join(home, "Downloads", defaultPath)
	}
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: e.win, Title: "保存截图", DefaultPath: defaultPath, CreateDirectories: true, Filters: []mygo.FileFilter{{Name: "PNG", Extensions: []string{"png"}}}})
	if err != nil || path == "" {
		return false, err
	}
	err = os.WriteFile(path, png, 0600)
	return err == nil, err
}

func (e *shotEditor) finish(status string, err error) {
	if err != nil {
		status = "处理失败：" + err.Error()
	}
	e.status = status
	e.busy = false
	e.refreshOverlay()
}
