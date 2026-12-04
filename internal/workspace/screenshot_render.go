package workspace

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Render in pixel space with the same painter as preview. Bound the size of
// each intermediate raster image while preserving the original DPI/dimensions.
func (s *shotDocument) render(r image.Rectangle) image.Image {
	if s.cursor == 0 {
		return s.original.SubImage(r)
	}
	const limit = 16 << 20
	rows := max(1, limit/r.Dx())
	b := s.bitmaps()
	var joined *image.RGBA
	for y := r.Min.Y; y < r.Max.Y; y += rows {
		tile := image.Rect(r.Min.X, y, r.Max.X, min(y+rows, r.Max.Y))
		img := ui.Render(func(c *ui.Context) {
			ui.Box(c).Size(float32(tile.Dx()), float32(tile.Dy())).Draw(func(p *ui.Painter, _ ui.Rect) {
				s.draw(p, shotViewport{bounds: tile, scale: 1}, nil, b)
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
				win.Invalidate()
			}
		})
	}()
}

func (e *shotEditor) export(copyImage bool) {
	if e.busy || e.draft != nil || e.deliver == nil {
		return
	}
	e.busy = true
	e.status = "正在生成 PNG…"
	doc := e.doc // while busy, history is immutable
	deliver := e.deliver
	e.job(func() func() {
		var buf bytes.Buffer
		err := png.Encode(&buf, doc.render(doc.bounds()))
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
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: e.win, Title: "保存截图", DefaultPath: time.Now().Format("截图-20060102-150405.png"), CreateDirectories: true, Filters: []mygo.FileFilter{{Name: "PNG", Extensions: []string{"png"}}}})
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
}

func (e *shotEditor) blur(m shotEdit) {
	e.busy = true
	e.status = "正在模糊选区…"
	doc := e.doc
	e.job(func() func() {
		// Include previous marks, not just the original screenshot.
		m.blur = blurShot(doc.render(m.rect()), max(6, int(m.width*3)))
		return func() { e.commit(m); e.finish("", nil) }
	})
}

// Two separable box passes approximate a Gaussian. Average only pixels
// inside the selection, so cropped-out content cannot bleed back in.
func blurShot(src image.Image, radius int) *image.RGBA {
	r := image.Rectangle{Max: src.Bounds().Size()}
	a, b := image.NewRGBA(r), image.NewRGBA(r)
	draw.Draw(a, r, src, src.Bounds().Min, draw.Src)
	for range 2 {
		for y := 0; y < r.Dy(); y++ {
			blurStrip(a.Pix[y*a.Stride:], b.Pix[y*b.Stride:], 4, r.Dx(), radius)
		}
		for x := 0; x < r.Dx(); x++ {
			blurStrip(b.Pix[4*x:], a.Pix[4*x:], a.Stride, r.Dy(), radius)
		}
	}
	return a
}

func blurStrip(src, dst []byte, stride, n, radius int) {
	var sum [4]int
	left, right := 0, 0
	for i := 0; i < n; i++ {
		for right < min(n, i+radius+1) {
			for k := range sum {
				sum[k] += int(src[right*stride+k])
			}
			right++
		}
		if left < i-radius {
			for k := range sum {
				sum[k] -= int(src[left*stride+k])
			}
			left++
		}
		for k, v := range sum {
			dst[i*stride+k] = uint8(v / (right - left))
		}
	}
}
