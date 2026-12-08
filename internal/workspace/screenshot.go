package workspace

import (
	"context"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const screenshotMenuDelay = 250 * time.Millisecond

type screenshotState struct {
	pins             map[*mygo.Window]struct{} // independent desktop panels
	hotKeys          screenshotHotKeys
	shortcutPlatform screenshotShortcutPlatform
	recording        string
	closed           bool
	pending          func()             // cancels a capture queued while the menu dismisses
	cancel           context.CancelFunc // active until capture, selection, and editing have ended
	dismissOverlay   func()             // synchronous native teardown during workspace shutdown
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
	if err := requestPermission(); err != nil {
		cancel()
		w.shots.cancel = nil
		if w.closed || w.shots.closed {
			return
		}
		if w.win != nil {
			w.win.Focus()
		}
		w.notify(err.Error())
		return
	}
	go func() {
		defer cancel()
		err := runScreenshotOverlay(ctx, region, func(dismiss func()) {
			w.shots.dismissOverlay = dismiss
		}, w.mountScreenshotOverlayEditor)
		mygo.RunOnMain(func() {
			w.shots.cancel = nil
			w.shots.dismissOverlay = nil
			if err != nil && !w.closed && !w.shots.closed {
				if w.win != nil {
					w.win.Focus()
				}
				w.notify("截图失败：" + err.Error())
			}
		})
	}()
}

func (w *workspace) closeScreenshots() {
	w.shots.closed = true
	for win := range w.shots.pins {
		win.Close()
	}
	if w.shots.pending != nil {
		w.shots.pending()
		w.shots.pending = nil
	}
	if w.shots.cancel != nil {
		w.shots.cancel()
		w.shots.cancel = nil
	}
	if dismiss := w.shots.dismissOverlay; dismiss != nil {
		w.shots.dismissOverlay = nil
		dismiss()
	}
	w.shots.recording = ""
	w.shots.hotKeys.unbind(w.screenshotShortcutPlatform())
}
