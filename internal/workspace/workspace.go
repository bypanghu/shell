// Package workspace owns live sessions independently of which page is visible.
package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type workspace struct {
	win        *mygo.Window
	menuBar    *mygo.Tray
	path       string
	loadErr    error
	unlockKey  []byte
	settings   config.Settings
	sessions   []*session
	active     *session
	monitor    activeHostMonitor
	nextID     int
	page       string
	closed     bool
	profilesUI hostState
	hostFiles  *hostFileBrowser
	prefs      settingsState
	shots      screenshotState
	messages   []string

	loginPending bool // waiting for the first window reveal after login
}

func loadWorkspace(dir string, pathErr error) *workspace {
	w := &workspace{settings: config.Defaults(), loadErr: pathErr}
	if pathErr == nil {
		w.path = filepath.Join(dir, "dev.cyros.shell", "settings.json")
		w.unlockKey = config.DeriveAppUnlockKey(w.path)
		w.settings, w.loadErr = config.Load(w.path)
	}
	if w.loadErr != nil {
		w.notify("无法读取配置，已暂停保存：" + w.loadErr.Error())
	}
	return w
}

// OpenWindow is called on MyGo's main thread after the application is ready.
func OpenWindow() {
	w := loadWorkspace(os.UserConfigDir())
	w.loginPending = runtime.GOOS == "darwin" && mygo.App.WasOpenedAtLogin()
	w.win = mygo.NewWindow(mygo.WindowOptions{Title: "Cyros Shell", Width: 1200, Height: 760, Hidden: w.loginPending,
		MinWidth: 720, MinHeight: 440, TitleBarStyle: mygo.TitleBarHidden, Content: ui.View(w.layout)})
	w.bindWindowLifecycle()
	if err := w.applyMenuBarIcon(); err != nil {
		w.notify(err.Error())
	}
	w.applyTheme()
	w.bindScreenshots()
	if w.loginPending {
		// Keep the Dock as a fallback if the status item failed to register.
		if w.menuBar != nil {
			mygo.App.Dock.Hide()
		}
		return
	}
	w.openLocal()
	w.refresh()
}

func (w *workspace) close() {
	if w.closed {
		return
	}
	w.closed = true
	w.syncHostMonitor()
	w.closeMenuBarIcon()
	w.stopHostFiles()
	w.leaveProfiles()
	if w.page == "settings" {
		w.endSettings()
	}
	w.closeScreenshots()
	w.closeSessions()
	clear(w.unlockKey)
	w.unlockKey = nil
}

func (w *workspace) show(page string) {
	if page == w.page {
		return
	}
	if w.page == hostFilesPage {
		if w.confirmHostFileNavigation(func() { w.show(page) }) {
			return
		}
		w.stopHostFiles()
	}
	if w.page == "" && w.active != nil {
		w.active.captureDigest()
	}
	if w.page == "settings" {
		w.endSettings()
	}
	if w.page == "profiles" {
		w.leaveProfiles()
	}
	w.page = page
	w.syncHostMonitor()
	if page == "settings" {
		w.beginSettings()
	}
	w.refresh()
}

func (w *workspace) refresh() {
	if !w.closed && w.win != nil {
		w.win.Invalidate()
	}
}

func (w *workspace) notify(message string) {
	if !w.closed {
		w.messages = append(w.messages, message)
		w.refresh()
	}
}

func (w *workspace) saveSettings(next config.Settings) error {
	if w.loadErr != nil {
		return fmt.Errorf("请先修复配置并重启：%w", w.loadErr)
	}
	if err := config.Save(w.path, next); err != nil {
		return err
	}
	w.settings = next
	return nil
}
