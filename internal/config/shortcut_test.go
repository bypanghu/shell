package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNormalizeShortcut(t *testing.T) {
	for in, want := range map[string]string{
		"Ctrl + Cmd + 4":        "ctrl+meta+4",
		"Command+Shift+A":       "shift+meta+a",
		"alt+Return":            "alt+enter",
		"mod+,":                 "meta+,",
		"super+x":               "meta+x",
		"win+option+f1":         "alt+meta+f1",
		"shift++":               "shift++",
		"ctrl+shift++":          "ctrl+shift++",
		"ctrl+alt+shift+meta+0": "ctrl+alt+shift+meta+0",
		"":                      "",
	} {
		if got := NormalizeShortcut(in); got != want {
			t.Errorf("NormalizeShortcut(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateShortcut(t *testing.T) {
	for _, key := range []string{"", "ctrl+meta+4", "ctrl+meta+3", "alt+meta+f1", "shift+alt+p", "ctrl+shift+=", "ctrl+alt+delete", "meta+alt+shift+7", "ctrl+meta+shift+,"} {
		if err := ValidateShortcut(key); err != nil {
			t.Errorf("ValidateShortcut(%q) = %v, want nil", key, err)
		}
	}
	for key, want := range map[string]string{
		"a":               ErrShortcutNeedsModifier.Error(),
		"shift+a":         ErrShortcutNeedsModifier.Error(),
		"f5":              ErrShortcutNeedsModifier.Error(),
		"ctrl+hyper+a":    "快捷键格式无效",
		"ctrl+ctrl+a":     "快捷键格式无效",
		"ctrl+meta+é":     "快捷键格式无效",
		"ctrl+meta+f21":   "快捷键格式无效",
		"ctrl+meta+f0":    "快捷键格式无效",
		"ctrl+meta+a+b":   "快捷键格式无效",
		"meta+tab":        "此快捷键已被系统保留，请更换",
		"meta+space":      "此快捷键已被系统保留，请更换",
		"meta+shift+3":    "此快捷键已被系统保留，请更换",
		"meta+q":          "此快捷键已被系统保留，请更换",
		"alt+meta+escape":     "此快捷键已被系统保留，请更换",
		"ctrl+shift+meta+3":   "此快捷键已被系统保留，请更换",
		"ctrl+shift+meta+4":   "此快捷键已被系统保留，请更换",
		"cmd+c":               "此快捷键会与编辑器或终端的常用按键冲突，请更换",
		"meta+z":              "此快捷键会与编辑器或终端的常用按键冲突，请更换",
		"Command+S":           "此快捷键会与编辑器或终端的常用按键冲突，请更换",
		"ctrl+c":              "此快捷键会与编辑器或终端的常用按键冲突，请更换",
		"ctrl+z":              "此快捷键会与编辑器或终端的常用按键冲突，请更换",
		"meta+,":              "与「设置」的快捷键冲突，请更换",
		"ctrl+,":              "与「设置」的快捷键冲突，请更换",
	} {
		if err := ValidateShortcut(key); err == nil || err.Error() != want {
			t.Errorf("ValidateShortcut(%q) = %v, want %q", key, err, want)
		}
	}
	// The defaults pass the rules the settings page applies to a new key.
	if err := Defaults().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestScreenshotShortcutsConflict(t *testing.T) {
	for _, s := range []ScreenshotShortcuts{{Region: "ctrl+meta+4", Display: "Ctrl + Cmd + 4"}, {Region: "ctrl+meta+3", Display: "ctrl+meta+3"}} {
		if err := s.Validate(); err == nil || err.Error() != "区域截图和全屏截图的快捷键不能相同" {
			t.Errorf("%+v.Validate() = %v, want the conflict", s, err)
		}
	}
	for _, s := range []ScreenshotShortcuts{{}, {Display: "ctrl+meta+3"}, {Region: "alt+shift+4", Display: "alt+shift+3"}} {
		if err := s.Validate(); err != nil {
			t.Errorf("%+v.Validate() = %v, want nil", s, err)
		}
	}
}

func TestScreenshotShortcutsPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app", "settings.json")
	// A file from before the shortcuts existed gets the defaults.
	b, err := json.MarshalIndent(Defaults(), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var older map[string]any
	if err := json.Unmarshal(b, &older); err != nil {
		t.Fatal(err)
	}
	delete(older, "screenshots")
	if b, err = json.MarshalIndent(older, "", "  "); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil || !reflect.DeepEqual(s, Defaults()) {
		t.Fatalf("older file: got %+v, %v", s.Screenshots, err)
	}
	// Explicit values round-trip, a disabled one included.
	s.Screenshots = ScreenshotShortcuts{Region: "alt+shift+4"}
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(path); err != nil || !reflect.DeepEqual(got, s) {
		t.Fatalf("got %+v, %v", got.Screenshots, err)
	}
	for _, bad := range []ScreenshotShortcuts{{Region: "a"}, {Region: "ctrl+meta+tab"}, {Region: "ctrl+meta+5", Display: "ctrl+meta+5"}} {
		s.Screenshots = bad
		if err := Save(path, s); err == nil {
			t.Errorf("saved %+v", bad)
		}
	}
	// A hand-edited key is checked on load like every other field.
	s.Screenshots = ScreenshotShortcuts{Region: "meta+,"}
	if b, err = json.Marshal(s); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || err.Error() != "与「设置」的快捷键冲突，请更换" {
		t.Fatalf("loading a reserved shortcut: %v", err)
	}
}
