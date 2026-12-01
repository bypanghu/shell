package main

import (
	"strings"
	"testing"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDeleteSavedHost(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	path := preferencesPath(t)
	s := config.Defaults()
	for _, name := range []string{"First", "Second"} {
		s.Profiles = append(s.Profiles, config.Profile{Label: name, Host: "example.test", Port: 22, Color: "#669988"})
	}
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.StartApp(t, application, nsgotest.PendingAlerts(), nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(1000, 680))
	app.Press("id:hosts")
	app.Press("id:add-host")
	if app.Exists("id:delete-host") {
		t.Fatal("new host must not show delete")
	}
	app.Press("role:button 取消")
	app.Press("id:edit-host-0")
	remove, cancel := app.Find("id:delete-host").WindowFrame(), app.Find("role:button 取消").WindowFrame()
	if remove.Origin.X+remove.Size.Width > cancel.Origin.X {
		t.Fatal("delete must be at the left of the footer")
	}
	app.Press("id:delete-host")
	if alerts := app.Alerts(); len(alerts) != 1 || !strings.Contains(alerts[0].Title, "First") {
		t.Fatal("expected confirmation naming the saved host")
	}
	app.Answer(0)
	app.Find("id:host-editor-dialog")
	if got := loadPreferences(t, path); len(got.Profiles) != 2 {
		t.Fatal("cancelled delete changed profiles")
	}
	app.Press("id:delete-host")
	app.Answer(1)
	if app.Exists("id:host-editor-dialog") || app.Exists("text:First") {
		t.Fatal("deleted host still displayed")
	}
	app.Find("role:button 编辑主机 Second")
	if got := loadPreferences(t, path); len(got.Profiles) != 1 || got.Profiles[0].Label != "Second" {
		t.Fatal("wrong saved profiles after delete")
	}
	app.Press("id:edit-host-0")
	app.Press("id:delete-host")
	app.Answer(1)
	app.Find("text:尚未保存 SSH 主机")
	if len(loadPreferences(t, path).Profiles) != 0 {
		t.Fatal("last host still persisted")
	}
}
