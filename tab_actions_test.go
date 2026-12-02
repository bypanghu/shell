package main

import (
	"fmt"
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTabContextActions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	app := nsgotest.StartApp(t, application, nsgotest.Size(1100, 640))
	menu := func(id int) { app.RightClick(fmt.Sprintf("id:session-tab-%d", id)) }
	has := func(id int) bool { return app.Exists(fmt.Sprintf("id:session-tab-%d", id)) }
	menu(1)
	for _, name := range []string{"关闭其他", "关闭左侧", "关闭右侧", "复制 IP"} {
		if app.Enabled("role:menuitem " + name) {
			t.Fatalf("%s should be disabled for only local session", name)
		}
	}
	app.Press("role:menuitem 复制一个")
	if !app.Find("id:session-tab-2").Props.Selected || !has(1) {
		t.Fatal("duplicate did not create a separate active session")
	}
	for range 3 {
		app.Press("id:new-session")
	}
	menu(1)
	if app.Enabled("role:menuitem 关闭左侧") || !app.Enabled("role:menuitem 关闭右侧") {
		t.Fatal("first tab should only be able to close to the right")
	}
	app.Key("escape")
	menu(5)
	if app.Enabled("role:menuitem 关闭右侧") || !app.Enabled("role:menuitem 关闭左侧") {
		t.Fatal("last tab should only be able to close to the left")
	}
	app.Key("escape")
	menu(3)
	app.Press("role:menuitem 关闭左侧")
	if has(1) || has(2) || !has(3) || !has(4) || !app.Find("id:session-tab-5").Props.Selected {
		t.Fatal("close left changed the wrong sessions")
	}
	menu(4)
	app.Press("role:menuitem 关闭右侧")
	if has(5) || !app.Find("id:session-tab-4").Props.Selected {
		t.Fatal("close right did not activate the surviving target")
	}
	menu(3)
	app.Press("role:menuitem 关闭其他")
	if has(4) || !app.Find("id:session-tab-3").Props.Selected {
		t.Fatal("close others did not preserve the target")
	}
}
