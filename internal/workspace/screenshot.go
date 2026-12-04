package workspace

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const screenshotMenuDelay = 250 * time.Millisecond

type screenshotState struct {
	hotKeys          screenshotHotKeys
	shortcutPlatform screenshotShortcutPlatform
	recording        string
	closed           bool
	pending          func() // cancels a capture queued while the menu dismisses
	cancel           context.CancelFunc
	editors          map[*mygo.Window]struct{}
}

var shotCameraIcon, _ = ui.ParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 4H10L8 7H4a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V9a2 2 0 0 0-2-2h-4z"/><circle cx="12" cy="13" r="3"/></svg>`))

func (w *workspace) screenshotMenu(c *ui.Context) {
	drawScreenshotMenu(c, w.settings.Screenshots.Region, w.settings.Screenshots.Display, func(region bool) {
		w.shots.queueCapture(region, func(delay time.Duration, fire func()) func() {
			timer := time.AfterFunc(delay, func() { mygo.RunOnMain(fire) })
			return func() { timer.Stop() }
		}, w.takeScreenshot)
	})
}

// Keep the timer on the workspace so dismissing the popup doesn't kill it.
// schedule must dispatch its callback on the UI thread after the delay.
func (s *screenshotState) queueCapture(region bool, schedule func(time.Duration, func()) func(), capture func(bool)) {
	if s.pending != nil || s.cancel != nil || s.closed {
		return
	}
	s.pending = schedule(screenshotMenuDelay, func() {
		s.pending = nil
		if !s.closed {
			capture(region)
		}
	})
}

func drawScreenshotMenu(c *ui.Context, regionKey, displayKey string, selectMode func(bool)) {
	b := ui.ButtonBase(c).Key("screenshot-menu").Size(32, 32).Label("截图菜单").Tooltip("截图").AlignItems(ui.Center).Justify(ui.Center).Radius(appCornerRadius)
	applyControlFeedback(b, c.Theme(), false)
	b.Children(func() {
		if shotCameraIcon != nil {
			ui.Icon(c, shotCameraIcon).Size(16, 16).TextColor(c.Theme().Text)
		}
	})
	b.Menu(func(m *ui.Menu) {
		item := func(label, key string, region bool) {
			// The actual binding is global. Render the chord without installing a second handler.
			if key != "" {
				label += "    " + screenshotShortcutLabel(key)
			}
			if m.Item(label).Chosen() {
				selectMode(region)
			}
		}
		item("区域截图", regionKey, true)
		item("全屏截图（主显示器）", displayKey, false)
	})
}

func (w *workspace) takeScreenshot(region bool) {
	w.takeScreenshotWithPermission(region, requestScreenshotPermission)
}

func (w *workspace) takeScreenshotWithPermission(region bool, requestPermission func() error) {
	if w.closed || w.shots.closed || w.shots.cancel != nil {
		return
	}
	if w.shots.pending != nil {
		return
	} // a menu capture is already queued
	ctx, cancel := context.WithCancel(context.Background())
	w.shots.cancel = cancel
	// Prompt as the app (not as the child process). The existing system
	// capture picker is still needed: MyGo's CapturePage only captures app content.
	if err := requestPermission(); err != nil {
		cancel()
		w.shots.cancel = nil
		if w.win != nil {
			w.win.Focus()
		}
		w.notify(err.Error())
		return
	}
	go func() {
		defer cancel()
		img, err := captureScreenshot(ctx, region)
		mygo.RunOnMain(func() {
			w.shots.cancel = nil
			if w.closed || w.shots.closed {
				return
			}
			if err != nil {
				if w.win != nil {
					w.win.Focus()
				}
				w.notify("截图失败：" + err.Error())
			} else if img != nil {
				w.openScreenshotEditor(img)
			}
		})
	}()
}

func (w *workspace) closeScreenshots() {
	w.shots.closed = true
	if w.shots.pending != nil {
		w.shots.pending()
		w.shots.pending = nil
	}
	if w.shots.cancel != nil {
		w.shots.cancel()
		w.shots.cancel = nil
	}
	w.shots.recording = ""
	w.shots.hotKeys.unbind(w.screenshotShortcutPlatform())
	for win := range w.shots.editors {
		win.Destroy()
	}
	clear(w.shots.editors)
}

// Keep the unedited PNG in a private directory, never on the desktop.
func captureScreenshot(ctx context.Context, region bool) (*image.RGBA, error) {
	dir, err := os.MkdirTemp("", "shell-capture-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "screen.png")
	mode := "-m"
	if region {
		mode = "-is"
	}
	output, err := exec.CommandContext(ctx, "/usr/sbin/screencapture", "-x", "-t", "png", mode, path).CombinedOutput()
	// Escape can exit with status 1 and no diagnostics or file.
	var exit *exec.ExitError
	if region && len(output) == 0 && (err == nil || errors.As(err, &exit) && exit.ExitCode() == 1) {
		if _, statErr := os.Stat(path); errors.Is(statErr, os.ErrNotExist) {
			return nil, nil
		}
	}
	if err != nil {
		if len(output) == 0 {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s", err, output)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba, nil
	}
	rgba := image.NewRGBA(img.Bounds())
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return rgba, nil
}
