package main

import (
	"strconv"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestWorkspaceWidths(t *testing.T) {
	for _, width := range []int{720, 960, 1440} {
		t.Run(strconv.Itoa(width), func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			t.Setenv("SHELL", "/bin/sh")
			app := nsgotest.StartApp(t, application, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(core.Points(width), 600))
			rail, term := app.Find("id:sidebar").WindowFrame(), app.Find("id:terminal").WindowFrame()
			icon, plus := app.Find("id:app-icon").WindowFrame(), app.Find("id:new-session").WindowFrame()
			if rail.Size.Width != 44 || term.Size.Width < core.Points(width)-90 || icon.Origin.Y+icon.Size.Height > plus.Origin.Y {
				t.Fatalf("expected compact rail beside full terminal at width %d", width)
			}
			app.Screenshot("workspace-" + strconv.Itoa(width) + ".png")
		})
	}
}
