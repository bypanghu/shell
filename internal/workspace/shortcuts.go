package workspace

import (
	"fmt"
	"runtime"
	"strings"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type screenshotShortcutPlatform interface {
	Register(string, func()) error
	Unregister(string)
}

type screenshotHotKey struct {
	acc string // only set when we own the platform registration
	err error
}

type screenshotHotKeys struct {
	region, display screenshotHotKey
	suspended       bool
}

func (live *screenshotHotKeys) unbind(platform screenshotShortcutPlatform) {
	for _, key := range []screenshotHotKey{live.region, live.display} {
		if key.acc != "" {
			platform.Unregister(key.acc)
		}
	}
	*live = screenshotHotKeys{}
}

// Unbind both before claiming either new key: the user may have swapped them.
func (live *screenshotHotKeys) bind(platform screenshotShortcutPlatform, keys config.ScreenshotShortcuts, suspended bool, fire func(bool)) {
	live.unbind(platform)
	live.suspended = suspended
	if suspended {
		return
	}
	register := func(key string, region bool) screenshotHotKey {
		if key == "" {
			return screenshotHotKey{}
		}
		acc := config.NormalizeShortcut(key) // MyGo accepts meta, ctrl, alt and shift.
		if err := platform.Register(acc, func() { fire(region) }); err != nil {
			return screenshotHotKey{err: err}
		}
		return screenshotHotKey{acc: acc}
	}
	live.region, live.display = register(keys.Region, true), register(keys.Display, false)
}

func (w *workspace) screenshotShortcutPlatform() screenshotShortcutPlatform {
	if w.shots.shortcutPlatform != nil {
		return w.shots.shortcutPlatform
	}
	return mygo.GlobalShortcut
}

func (w *workspace) bindScreenshots() {
	if !w.closed && !w.shots.closed {
		w.shots.hotKeys.bind(w.screenshotShortcutPlatform(), w.settings.Screenshots, w.shots.recording != "", w.takeScreenshot)
	}
}

func (w *workspace) stopScreenshotShortcutRecording() {
	if w.shots.recording != "" {
		w.shots.recording = ""
		w.bindScreenshots()
	}
}

func hotKeyStatus(key string, live screenshotHotKeys, handle screenshotHotKey) (text string, problem bool) {
	switch {
	case key == "":
		return "已停用", false
	case live.suspended:
		return "录制新快捷键时暂停", false
	case handle.acc != "":
		return "已注册", false
	case handle.err == nil:
		return "正在注册…", false
	}
	// MyGo returns backend errors rather than a typed registration status.
	msg := strings.ToLower(handle.err.Error())
	switch {
	case strings.Contains(msg, "already registered"), strings.Contains(msg, "another application"), strings.Contains(msg, "already grabbed"):
		return "已被其他应用或系统占用，请更换", true
	case strings.Contains(msg, "cannot be used"), strings.Contains(msg, "not supported"), strings.Contains(msg, "unsupported"), strings.Contains(msg, "unknown key"):
		return "当前系统不支持此快捷键", true
	default:
		return "注册失败：" + handle.err.Error(), true
	}
}

var screenshotNamedKeys = map[string]ui.Key{
	"enter": ui.KeyEnter, "escape": ui.KeyEscape, "backspace": ui.KeyBackspace, "tab": ui.KeyTab,
	"space": ui.KeySpace, "delete": ui.KeyDelete, "home": ui.KeyHome, "end": ui.KeyEnd,
	"pageup": ui.KeyPageUp, "pagedown": ui.KeyPageDown, "left": ui.KeyLeft, "right": ui.KeyRight,
	"up": ui.KeyUp, "down": ui.KeyDown, "-": ui.KeyMinus, "=": ui.KeyEqual, ",": ui.KeyComma,
	".": ui.KeyPeriod, "/": ui.KeySlash, ";": ui.KeySemicolon, "'": ui.KeyQuote,
	"[": ui.KeyBracketLeft, "]": ui.KeyBracketRight, "\\": ui.KeyBackslash, "`": ui.KeyBackquote,
}

var screenshotModifiers = []struct {
	bit              ui.Modifiers
	name, mac, other string
}{
	{ui.Ctrl, "ctrl", "⌃", "Ctrl"}, {ui.Alt, "alt", "⌥", "Alt"}, {ui.Shift, "shift", "⇧", "Shift"}, {ui.Super, "meta", "⌘", "Super"},
}

func screenshotKeyName(key ui.Key) string {
	switch {
	case key >= ui.KeyA && key <= ui.KeyZ:
		return string(rune('a' + key - ui.KeyA))
	case key >= ui.Key0 && key <= ui.Key9:
		return string(rune('0' + key - ui.Key0))
	case key >= ui.KeyF1 && key <= ui.KeyF12:
		return fmt.Sprintf("f%d", key-ui.KeyF1+1)
	}
	for name, k := range screenshotNamedKeys {
		if k == key {
			return name
		}
	}
	return ""
}

func screenshotChord(ev ui.InputEvent) string {
	// macOS GlobalShortcut uses physical Carbon key codes regardless of the active layout.
	key := ev.Key
	if runtime.GOOS == "darwin" && ev.PhysicalKey != ui.KeyUnknown {
		key = ev.PhysicalKey
	}
	name := screenshotKeyName(key)
	if name == "" {
		return ""
	}
	var parts []string
	for _, m := range screenshotModifiers {
		if ev.Mods&m.bit != 0 {
			parts = append(parts, m.name)
		}
	}
	return strings.Join(append(parts, name), "+")
}

func screenshotShortcutLabel(key string) string {
	if key == "" {
		return "未设置"
	}
	parts := strings.Split(config.NormalizeShortcut(key), "+")
	name := strings.ToUpper(parts[len(parts)-1])
	if name == "PLUS" || name == "" {
		name = "+"
	}
	special := map[string]string{"BACKSPACE": "⌫", "DELETE": "⌦", "ENTER": "↩", "ESCAPE": "Esc", "SPACE": "Space", "TAB": "⇥", "UP": "↑", "DOWN": "↓", "LEFT": "←", "RIGHT": "→", "HOME": "↖", "END": "↘", "PAGEUP": "⇞", "PAGEDOWN": "⇟"}
	if label := special[name]; label != "" {
		name = label
	}
	var display []string
	mac := runtime.GOOS == "darwin"
	join := "+"
	if mac {
		join = ""
	}
	for _, p := range parts[:len(parts)-1] {
		for _, m := range screenshotModifiers {
			if p == m.name {
				if mac {
					display = append(display, m.mac)
				} else {
					display = append(display, m.other)
				}
			}
		}
	}
	return strings.Join(append(display, name), join)
}
