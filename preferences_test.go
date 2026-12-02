package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/fonts"
	"cyros.com/shell/internal/localshell"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func openPreferences(t *testing.T) (*nsgotest.App, *nsgotest.Surface) {
	t.Helper()
	app := nsgotest.StartApp(t, application, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(1000, 640))
	app.Press("role:button 设置")
	return app, app.Surface("title:设置")
}

func preferencesPath(t *testing.T) string {
	t.Helper()
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "dev.cyros.shell", "settings.json")
}

func loadPreferences(t *testing.T, path string) config.Settings {
	t.Helper()
	s, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPreferencesWithoutRetiredStylingControls(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	_, prefs := openPreferences(t)
	prefs.Find("role:tab 通用")
	prefs.Find("id:font-picker")
	prefs.Find("id:font-size")
	prefs.Find("role:button 检查更新")
	assertNoStyling := func() {
		t.Helper()
		for _, selector := range []string{
			"role:tab 外观与字体", "role:tab 终端主题",
			"id:corner-radius", "id:terminal-theme-picker",
			"id:terminal-theme-preview", "id:theme-color-background",
			"role:button 导入主题…", "role:button 导出主题…",
		} {
			if prefs.Exists(selector) {
				t.Errorf("removed styling control is still available: %s", selector)
			}
		}
	}
	assertNoStyling()
	prefs.Press("role:tab 终端行为")
	prefs.Find("id:cursor-style")
	assertNoStyling()
}

func TestAppearancePreferencesSelectCancelAndSave(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	path := preferencesPath(t)
	app, prefs := openPreferences(t)
	const picker = "id:theme-picker"
	assertChoice := func(want string) {
		t.Helper()
		if got := prefs.Find(picker).Props.Value.Text; got != want {
			t.Fatalf("appearance selection = %q, want %q", got, want)
		}
	}
	selectChoice := func(label string) {
		t.Helper()
		prefs.Press(picker)
		prefs.Press("role:option " + label)
		assertChoice(label)
	}

	assertChoice("跟随系统")
	selectChoice("浅色")
	prefs.Press("role:tab 终端行为")
	prefs.Press("role:tab 通用")
	assertChoice("浅色")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("selecting a draft should not write settings: %v", err)
	}
	prefs.Press("role:button 取消保存")
	assertChoice("跟随系统")
	if prefs.Enabled("role:button 保存") {
		t.Fatal("cancel left preferences dirty")
	}

	for _, choice := range []struct{ label, mode string }{
		{"浅色", config.AppearanceLight}, {"深色", config.AppearanceDark}, {"跟随系统", config.AppearanceSystem},
	} {
		selectChoice(choice.label)
		prefs.Press("role:button 保存并应用")
		if got := loadPreferences(t, path).Appearance; got != choice.mode {
			t.Fatalf("saved appearance = %q, want %q", got, choice.mode)
		}
		prefs.Close()
		app.Press("role:button 设置")
		prefs = app.Surface("title:设置")
		assertChoice(choice.label)
	}
}

func TestFontPreferencesValidateCancelAndSave(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	path := preferencesPath(t)
	initial := config.Defaults()
	initial.Profiles = []config.Profile{{Label: "Work", Host: "example.com", User: "remote", Port: 2222, Color: "#44AABB"}}
	if err := config.Save(path, initial); err != nil {
		t.Fatal(err)
	}
	app, prefs := openPreferences(t)
	const sizeField = "id:font-size"
	setSize := func(value string) {
		prefs.Clear(sizeField)
		prefs.Type(sizeField, value)
	}

	setSize("73")
	prefs.Press("role:button 保存并应用")
	prefs.Find("text:字号必须是 8–72 之间的整数")
	if got := loadPreferences(t, path).Size; got != initial.Size {
		t.Fatalf("invalid size changed the saved settings: %d", got)
	}
	prefs.Press("role:button 取消保存")
	if got := prefs.Find(sizeField).Text; got != strconv.Itoa(initial.Size) {
		t.Fatalf("cancel left an unsaved size in the field: %q", got)
	}
	if prefs.Enabled("role:button 保存") {
		t.Fatal("cancel left preferences dirty")
	}

	families, err := fonts.Families()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(families, func(family string) bool { return family != initial.Font })
	if i < 0 {
		t.Fatal("no alternative terminal font available")
	}
	font := families[i]
	prefs.Press("id:font-picker")
	prefs.Type("label:搜索系统字体", font)
	prefs.Press("role:option " + font)
	setSize("19")
	prefs.Press("role:tab 终端行为")
	prefs.Press("role:tab 通用")
	if got := prefs.Find(sizeField).Text; got != "19" {
		t.Fatalf("switching sections lost the draft font size: %q", got)
	}
	prefs.Press("role:button 保存并应用")
	s := loadPreferences(t, path)
	if s.Font != font || s.Size != 19 {
		t.Fatalf("font preferences not persisted: font = %q, size = %d", s.Font, s.Size)
	}
	if !slices.Equal(s.Profiles, initial.Profiles) {
		t.Fatalf("saving preferences changed an SSH profile: %+v", s.Profiles)
	}
	prefs.Close()
	app.Press("role:button 设置")
	prefs = app.Surface("title:设置")
	if got := prefs.Find(sizeField).Text; got != "19" {
		t.Fatalf("reopened preferences did not show the saved font size: %q", got)
	}
}

func TestLocalShellPreferences(t *testing.T) {
	if !slices.Contains(localshell.Available(), "/bin/bash") {
		t.Skip("requires bash as a registered login shell")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("SHELL", "/bin/sh")
	if err := os.WriteFile(filepath.Join(home, ".bash_profile"), []byte(`printf %s "$SHELL" > "$HOME/bash-started"`), 0600); err != nil {
		t.Fatal(err)
	}
	app, prefs := openPreferences(t)
	prefs.Press("role:tab 终端行为")
	const picker = "id:local-shell-picker"
	if got := prefs.Find(picker).Props.Value.Text; got != "跟随系统" {
		t.Fatalf("default shell selection = %q", got)
	}
	choose := func(label string) {
		prefs.Press(picker)
		prefs.Press("role:option " + strconv.Quote(label))
	}
	choose("/bin/bash")
	prefs.Press("role:button 取消保存")
	if got := prefs.Find(picker).Props.Value.Text; got != "跟随系统" {
		t.Fatalf("cancel left shell selection = %q", got)
	}
	choose("/bin/bash")
	prefs.Press("role:button 保存并应用")
	if got := loadPreferences(t, preferencesPath(t)).LocalShell; got != "/bin/bash" {
		t.Fatalf("saved shell = %q", got)
	}
	prefs.Close()
	marker := filepath.Join(home, "bash-started")
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("saving should not launch a new shell: stat = %v", err)
	}
	app.Press("id:new-session")
	deadline := time.Now().Add(3 * time.Second)
	for {
		b, err := os.ReadFile(marker)
		if string(b) == "/bin/bash" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("bash login profile marker = %q, %v", b, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	app.Find("id:session-tab-1")
	app.Find("id:session-tab-2")
	app.Press("role:button 设置")
	prefs = app.Surface("title:设置")
	prefs.Press("role:tab 终端行为")
	if got := prefs.Find(picker).Props.Value.Text; got != "/bin/bash" {
		t.Fatalf("reopened shell selection = %q", got)
	}
	choose("跟随系统")
	prefs.Press("role:button 保存并应用")
	if got := loadPreferences(t, preferencesPath(t)).LocalShell; got != "" {
		t.Fatalf("restoring system default saved %q", got)
	}
}

func TestUnavailableLocalShellCanBeReset(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	s := config.Defaults()
	s.LocalShell = filepath.Join(t.TempDir(), "removed-shell")
	if err := config.Save(preferencesPath(t), s); err != nil {
		t.Fatal(err)
	}
	app, prefs := openPreferences(t)
	app.Find("text:没有打开的会话")
	prefs.Press("role:tab 终端行为")
	prefs.Press("id:local-shell-picker")
	prefs.Press("role:option 跟随系统")
	prefs.Press("role:button 保存并应用")
	prefs.Close()
	app.Press("role:button 打开Local Shell")
	app.Find("id:session-tab-1")
}

func TestTerminalPreferences(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	app, prefs := openPreferences(t)
	prefs.Press("role:tab 终端行为")
	for _, id := range []string{"copy-on-select", "right-click-paste", "line-numbers", "cursor-blink"} {
		prefs.Press("id:" + id)
	}
	prefs.Press("id:cursor-style")
	prefs.Press("role:option 竖线")
	prefs.Press("role:button 保存并应用")
	s := loadPreferences(t, preferencesPath(t))
	if !s.CopyOnSelect || s.RightClickPaste || !s.LineNumbers || s.CursorBlink || s.CursorStyle != config.CursorBar {
		t.Fatalf("terminal preferences not persisted: %+v", s)
	}
	prefs.Close()
	app.Find("id:terminal-line-numbers")
}
