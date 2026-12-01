package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestTerminalPreferences(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	app := nsgotest.StartApp(t, application, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(1000, 640))
	app.Press("role:button 设置")
	prefs := app.Surface("title:设置")
	prefs.Press("role:tab 终端行为")
	for _, id := range []string{"copy-on-select", "right-click-paste", "line-numbers", "cursor-blink"} {
		prefs.Press("id:" + id)
	}
	prefs.Press("id:cursor-style")
	prefs.Press("role:option 竖线")
	prefs.Screenshot("terminal-options.png")
	prefs.Press("role:button 保存并应用")
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	s, err := config.Load(filepath.Join(dir, "dev.cyros.shell", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !s.CopyOnSelect || s.RightClickPaste || !s.LineNumbers || s.CursorBlink || s.CursorStyle != "bar" {
		t.Fatalf("terminal preferences not persisted: %+v", s)
	}
	prefs.Press("role:tab 终端主题")
	prefs.Press("role:tab 深色主题")
	prefs.Find("id:terminal-theme-preview")
	prefs.Screenshot("terminal-theme.png")
	prefs.Close()
	app.Find("id:terminal-line-numbers")
	app.Screenshot("terminal-with-line-numbers.png")
}

func TestThemeImportPreviewCancelAndSave(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses headless native file picker responses")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	app := nsgotest.StartApp(t, application, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(1000, 640))
	app.Press("role:button 设置")
	prefs := app.Surface("title:设置")
	prefs.Press("role:tab 终端主题")
	prefs.Press("role:tab 深色主题")
	before := prefs.Find("id:terminal-theme-preview").Style.Background
	theme := config.Defaults().DarkTheme
	theme.Name, theme.Background = "深海", "#132235"
	data, err := config.ExportTheme(theme)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "theme.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	app.PickFiles = func(nsgotest.FilePick) []core.File { return []core.File{{Name: "theme.json", Path: path}} }
	prefs.Press("role:button 导入主题…")
	if prefs.Find("id:terminal-theme-preview").Style.Background != core.RGB(0x132235) {
		t.Fatal("preview did not use imported background")
	}
	prefs.Press("role:button 取消保存")
	if prefs.Find("id:terminal-theme-preview").Style.Background != before {
		t.Fatal("cancel did not restore the previous scheme")
	}
	prefs.Press("id:terminal-theme-picker")
	if prefs.Exists("role:option 深海") {
		t.Fatal("cancel kept the imported theme in the library")
	}
	prefs.Key("Escape")
	prefs.Press("role:button 导入主题…")
	prefs.Press("role:tab 浅色主题")
	prefs.Press("id:terminal-theme-picker")
	prefs.Press("role:option Solarized Light")
	prefs.Press("role:tab 深色主题")
	prefs.Press("role:button 导出主题…")
	if len(app.Saves) != 1 {
		t.Fatalf("expected an export, got %d", len(app.Saves))
	}
	exported, err := config.ImportTheme(bytes.NewReader(app.Saves[0].Data))
	if err != nil || exported != theme {
		t.Fatalf("exported wrong preview: %v, %v", exported, err)
	}
	prefs.Press("role:button 保存并应用")
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	s, err := config.Load(filepath.Join(dir, "dev.cyros.shell", "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if s.LightTheme != config.ThemePresets(false)[1] || s.DarkTheme != theme {
		t.Fatal("theme slots did not retain independent choices")
	}
	if !slices.Equal(s.CustomThemes, []config.TerminalTheme{theme}) {
		t.Fatalf("imported theme missing from the saved library: %+v", s.CustomThemes)
	}
}

func TestThemeEditorLivePreviewAndReusableThemes(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses headless hex picker input and app restart simulation")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	startApp := func() *nsgotest.App {
		return nsgotest.StartApp(t, application, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(1000, 640))
	}
	openEditor := func(app *nsgotest.App) *nsgotest.Surface {
		app.Press("role:button 设置")
		p := app.Surface("title:设置")
		p.Press("role:tab 终端主题")
		return p
	}
	p := openEditor(startApp())
	const nameField = "id:terminal-theme-name"
	const preview = "id:terminal-theme-preview"
	changeName := func(p *nsgotest.Surface, name string) {
		p.Clear(nameField)
		p.Type(nameField, name)
	}
	changeColor := func(p *nsgotest.Surface, field, hex string) {
		p.Press("id:theme-color-" + field)
		p.Clear("label:Hex color")
		p.Type("label:Hex color", hex)
		p.Key("Escape")
	}
	p.Press("role:tab 浅色主题")
	changeName(p, "霜白")
	changeColor(p, "background", "ABCDEF")
	if got := p.Find(preview).Style.Background; got != core.RGB(0xABCDEF) {
		t.Fatalf("editing the background did not update the preview: %v", got)
	}
	p.Press("role:tab 深色主题")
	changeName(p, "深海")
	changeColor(p, "ansi-15", "112233")
	if got := p.Find("id:terminal-theme-preview-ansi-15").Style.Background; got != core.RGB(0x112233) {
		t.Fatalf("editing a bright ANSI color did not update the preview: %v", got)
	}
	p.Press("role:tab 外观与字体")
	p.Press("role:tab 终端主题")
	p.Press("role:tab 浅色主题")
	if got := p.Find(nameField).Text; got != "霜白" || p.Find(preview).Style.Background != core.RGB(0xABCDEF) {
		t.Fatalf("light draft lost after switching slots and sections: %q", got)
	}
	p.Press("role:tab 深色主题")
	if got := p.Find(nameField).Text; got != "深海" {
		t.Fatalf("dark draft lost after switching slots: %q", got)
	}
	p.Press("role:button 取消保存")
	if got := p.Find(nameField).Text; got != config.Defaults().DarkTheme.Name {
		t.Fatalf("cancel kept an unsaved draft: %q", got)
	}
	changeName(p, "深海")
	changeColor(p, "background", "132235")
	changeColor(p, "ansi-15", "112233")
	// Changing the active choice before saving must still retain the named draft.
	p.Press("id:terminal-theme-picker")
	p.Press("role:option Solarized Dark")
	p.Press("role:button 保存并应用")
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "dev.cyros.shell", "settings.json")
	s, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	custom := config.Defaults().DarkTheme
	custom.Name, custom.Background, custom.Palette[15] = "深海", "#132235", "#112233"
	if s.LightTheme != config.Defaults().LightTheme || s.DarkTheme != config.ThemePresets(true)[1] || !slices.Equal(s.CustomThemes, []config.TerminalTheme{custom}) {
		t.Fatalf("library did not persist independently of active slots: %+v", s)
	}
	p.Close()

	p = openEditor(startApp())
	p.Press("role:tab 浅色主题")
	p.Press("id:terminal-theme-picker")
	p.Press("role:option 深海")
	if got := p.Find(preview).Style.Background; got != core.RGB(0x132235) {
		t.Fatalf("restored library did not supply the saved palette: %v", got)
	}
	p.Press("role:button 保存并应用")
	s, err = config.Load(path)
	if err != nil || s.LightTheme != custom || s.DarkTheme != config.ThemePresets(true)[1] || !slices.Equal(s.CustomThemes, []config.TerminalTheme{custom}) {
		t.Fatalf("could not reuse a saved custom theme in the other slot: %+v, %v", s, err)
	}
}
