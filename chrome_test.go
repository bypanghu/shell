package main

import (
	"os"
	"path/filepath"
	"testing"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestChromePreferences(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	app := nsgotest.StartApp(t, application, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(900, 600))
	icon, plus := app.Find("id:app-icon").WindowFrame(), app.Find("id:new-session").WindowFrame()
	if icon.Origin.Y+icon.Size.Height > plus.Origin.Y || icon.Origin.X >= plus.Origin.X+plus.Size.Width {
		t.Fatal("the app icon must be above the add button in the rail")
	}
	if got := app.Find("id:session-strip").Style.CornerRadius; got != 6 {
		t.Fatalf("default header radius %v", got)
	}
	app.Press("id:settings")
	prefs := app.Surface("title:设置")
	prefs.Focus("id:corner-radius-thumb")
	prefs.Key("right")
	prefs.Press("role:button 保存并应用")
	if got := app.Find("id:session-strip").Style.CornerRadius; got != 7 {
		t.Fatalf("header radius after save %v", got)
	}
	if prefs.Exists("text:已保存") || prefs.Exists("text:恢复 baby-blue") {
		t.Fatal("unexpected settings footer or reset caption")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	s, err := config.Load(filepath.Join(dir, "dev.cyros.shell", "settings.json"))
	if err != nil || s.CornerRadius != 7 {
		t.Fatalf("radius not persisted: %d, %v", s.CornerRadius, err)
	}
}
