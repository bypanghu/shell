package config

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

// ScreenshotShortcuts are the global hotkeys of the two screenshot modes, in
// the form RegisterHotKey takes: "ctrl+meta+4" is ⌃⌘4 on macOS. An empty key
// disables its mode.
type ScreenshotShortcuts struct {
	Region  string `json:"region"`  // 区域截图
	Display string `json:"display"` // 全屏截图（主显示器）
}

// The defaults mirror the system's ⌘⇧3 and ⌘⇧4 with ⌃ for ⇧: nothing in
// macOS holds ⌃⌘3 or ⌃⌘4, WeChat's screenshot keeps ⌃⌘A, and ⌘ keeps the
// keys from typing anything in a terminal.
const (
	DefaultScreenshotRegion  = "ctrl+meta+4"
	DefaultScreenshotDisplay = "ctrl+meta+3"

	// SettingsShortcut opens the settings page (workspace binds it). A global
	// shortcut of it would take the key from the app itself, so it is reserved.
	SettingsShortcut = "mod+,"
)

var ErrShortcutNeedsModifier = errors.New("快捷键必须包含 ⌘、⌃ 或 ⌥ 修饰键")

// NormalizeShortcut writes key as RegisterHotKey names it: lower case and
// without spaces, the modifiers by their own names in a fixed order and the
// key last. cmd, command, super and win are meta, option alt, control ctrl,
// return enter, and mod the platform key, meta. It does not check the names;
// ValidateShortcut does.
func NormalizeShortcut(key string) string {
	mods, name, _ := parseShortcut(key)
	return strings.Join(append(mods, name), "+")
}

// parseShortcut splits key into its modifiers, in the order NormalizeKey
// writes them, and its key name, with the aliases applied. ok is false for a
// modifier it does not know or one given twice.
func parseShortcut(key string) (mods []string, name string, ok bool) {
	parts := strings.Split(strings.ToLower(strings.ReplaceAll(key, " ", "")), "+")
	given, name := parts[:len(parts)-1], parts[len(parts)-1]
	if name == "" && len(parts) > 1 && parts[len(parts)-2] == "" {
		// "shift++" is Shift and the = key, which types +.
		given, name = parts[:len(parts)-2], "+"
	}
	if name == "return" {
		name = "enter"
	}
	alias := map[string]string{"cmd": "meta", "command": "meta", "super": "meta", "win": "meta", "option": "alt", "control": "ctrl", "mod": "meta"}
	var held []string
	for _, m := range given {
		if a, known := alias[m]; known {
			m = a
		}
		if !slices.Contains([]string{"ctrl", "alt", "shift", "meta"}, m) || slices.Contains(held, m) {
			return nil, "", false
		}
		held = append(held, m)
	}
	for _, m := range []string{"ctrl", "alt", "shift", "meta"} {
		if slices.Contains(held, m) {
			mods = append(mods, m)
		}
	}
	return mods, name, true
}

// shortcutKeyNames are the keys a global shortcut can be made of, as the ANSI
// keyboard types them unshifted and as OnKey names the rest: what every
// platform registers.
var shortcutKeyNames = map[string]bool{
	"plus": true, "minus": true, "enter": true, "escape": true, "tab": true, "backspace": true, "space": true, "delete": true,
	"home": true, "end": true, "pageup": true, "pagedown": true, "left": true, "right": true, "up": true, "down": true,
}
var shortcutSymbols = "`-=[]\\;',./"

func shortcutKey(name string) bool {
	if len(name) == 1 {
		c := name[0]
		return c == '+' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune(shortcutSymbols, rune(c))
	}
	return shortcutKeyNames[name] || functionKey(name)
}

// functionKey reports whether name is f1 to f20.
func functionKey(name string) bool {
	n, err := strconv.Atoi(strings.TrimPrefix(name, "f"))
	return len(name) > 1 && name[0] == 'f' && err == nil && n >= 1 && n <= 20
}

// systemShortcut reports whether macOS itself acts on the combination, or the
// Dock holds it, whatever the frontmost app is; a global shortcut of it would
// take it from the system. Windows and Linux give their logo key, meta there,
// the same role.
func systemShortcut(mods []string, name string) bool {
	has := func(m string) bool { return slices.Contains(mods, m) }
	switch name {
	case "tab", "space", "`", "q", "h", "m":
		return has("meta")
	case "3", "4", "5":
		// The system's screenshots, ⌘⇧3 to ⌘⇧5, and the same with ⌃.
		return has("meta") && has("shift") && (len(mods) == 2 || len(mods) == 3 && has("ctrl"))
	case "escape":
		return has("meta") && has("alt")
	}
	return false
}

// blockedShortcuts are the keys the app itself needs: the screenshot editor's
// copy, undo and save, and the terminal's interrupt and suspend, which a
// global shortcut would take from every session.
var blockedShortcuts = map[string]bool{
	"meta+c": true, "meta+z": true, "meta+s": true,
	"ctrl+c": true, "ctrl+z": true,
}

// ValidateShortcut accepts an empty key, which disables the shortcut, or a
// well-formed chord with ⌘, ⌃ or ⌥ in it: a bare key, or one with ⇧ alone,
// would be typed in a terminal or any other app. The combinations the system
// keeps, the editor's and the terminal's own keys, and the app's settings
// shortcut are refused as well.
func ValidateShortcut(key string) error {
	if key == "" {
		return nil
	}
	mods, name, ok := parseShortcut(key)
	switch {
	case !ok || !shortcutKey(name):
		return errors.New("快捷键格式无效")
	case !slices.Contains(mods, "meta") && !slices.Contains(mods, "ctrl") && !slices.Contains(mods, "alt"):
		return ErrShortcutNeedsModifier
	case systemShortcut(mods, name):
		return errors.New("此快捷键已被系统保留，请更换")
	case blockedShortcuts[strings.Join(append(mods, name), "+")]:
		return errors.New("此快捷键会与编辑器或终端的常用按键冲突，请更换")
	case name == "," && (slices.Contains(mods, "meta") || slices.Contains(mods, "ctrl")) && len(mods) == 1:
		return errors.New("与「设置」的快捷键冲突，请更换")
	}
	return nil
}

// Validate checks both shortcuts and that they differ, as one press cannot
// tell a region screenshot from a full one.
func (s ScreenshotShortcuts) Validate() error {
	for _, key := range []string{s.Region, s.Display} {
		if err := ValidateShortcut(key); err != nil {
			return err
		}
	}
	if s.Region != "" && NormalizeShortcut(s.Region) == NormalizeShortcut(s.Display) {
		return errors.New("区域截图和全屏截图的快捷键不能相同")
	}
	return nil
}
