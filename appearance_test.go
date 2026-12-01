package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSwitchWorkspaceAppearance(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	env := core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}
	app := nsgotest.StartApp(t, application, nsgotest.Environment(env), nsgotest.Size(1000, 680))
	id := app.Find("id:terminal").ID
	app.Press("id:settings")
	prefs := app.Surface("title:设置")
	for _, tc := range []struct {
		option, image string
		color         core.Color
	}{{"深色", "dark", core.RGB(0x161816)}, {"浅色", "light", core.RGB(0xF5F7F9)}} {
		prefs.Press("id:theme-picker")
		prefs.Press("role:option " + tc.option)
		prefs.Press("role:button 保存并应用")
		if app.Find("id:workspace").Style.Background != tc.color || prefs.Find("id:preferences").Style.Background != tc.color {
			t.Fatalf("%s not applied in both windows", tc.option)
		}
		if app.Find("id:terminal").ID != id {
			t.Fatal("switching appearance remounted the terminal")
		}
		app.Screenshot("workspace-" + tc.image + ".png")
		prefs.Screenshot("preferences-" + tc.image + ".png")
		if nsgotest.Target() == "" {
			env.Dark = tc.image == "light" // Force the opposite system appearance.
			app.SetEnvironment(env)
			if app.Find("id:workspace").Style.Background != tc.color {
				t.Fatal("forced appearance followed system")
			}
		}
	}
}
