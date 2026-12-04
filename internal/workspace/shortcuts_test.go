package workspace

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo/ui"
)

type fakeShotShortcuts struct {
	registered map[string]func()
	rejected   map[string]error
}

func (f *fakeShotShortcuts) Register(key string, fire func()) error {
	if f.registered[key] != nil {
		return errors.New("mygo: already registered")
	}
	if err := f.rejected[key]; err != nil {
		return err
	}
	f.registered[key] = fire
	return nil
}
func (f *fakeShotShortcuts) Unregister(key string) { delete(f.registered, key) }

func TestScreenshotHotKeysReregisterWithoutRestart(t *testing.T) {
	p := &fakeShotShortcuts{registered: map[string]func(){}, rejected: map[string]error{"alt+shift+4": errors.New("mygo: key cannot be used in a global shortcut")}}
	var live screenshotHotKeys
	var fired []bool
	fire := func(region bool) { fired = append(fired, region) }
	defs := config.Defaults().Screenshots
	live.bind(p, defs, false, fire)
	if len(p.registered) != 2 || live.region.acc != defs.Region || live.display.acc != defs.Display || live.suspended {
		t.Fatalf("defaults: %+v", live)
	}
	p.registered[defs.Region]()
	p.registered[defs.Display]()
	if len(fired) != 2 || !fired[0] || fired[1] {
		t.Fatalf("wrong callback modes: %v", fired)
	}
	live.bind(p, config.ScreenshotShortcuts{Region: defs.Display, Display: defs.Region}, false, fire)
	if live.region.acc != defs.Display || live.display.acc != defs.Region {
		t.Fatalf("swapped: %+v", live)
	}
	live.bind(p, config.ScreenshotShortcuts{Region: "alt+shift+4"}, false, fire)
	if status, _ := hotKeyStatus("alt+shift+4", live, live.region); status != "当前系统不支持此快捷键" || live.display.acc != "" || len(p.registered) != 0 {
		t.Fatalf("rebound: %+v, %s", live, status)
	}
	live.bind(p, defs, false, fire)
	live.bind(p, defs, true, fire)
	if !live.suspended || len(p.registered) != 0 {
		t.Fatalf("recording left %+v registered", live)
	}
	live.bind(p, defs, false, fire)
	if live.suspended || len(p.registered) != 2 {
		t.Fatalf("after recording: %+v", live)
	}
	p.registered["ctrl+alt+9"] = func() {}
	live.unbind(p)
	if len(p.registered) != 1 || p.registered["ctrl+alt+9"] == nil {
		t.Fatal("released keys not owned by screenshots")
	}
}

func TestScreenshotShortcutSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	w := &workspace{settings: config.Defaults()}
	w.shots.shortcutPlatform = &fakeShotShortcuts{registered: map[string]func(){}, rejected: map[string]error{
		"ctrl+meta+5":  errors.New("mygo: it may be used by another application"),
		"ctrl+meta+f9": errors.New("mygo: key cannot be used in a global shortcut"),
	}}
	w.bindScreenshots()
	draft := w.settings.Screenshots
	savedProblem := ""
	show := true
	app := ui.NewTester(func(c *ui.Context) {
		if show {
			w.screenshotPreferences(c, draft, func(next config.ScreenshotShortcuts) { draft = next; savedProblem = ""; c.Invalidate() })
		}
		ui.Button(c, "其他设置").OnClick(func() { w.stopScreenshotShortcutRecording(); show = false })
		ui.Button(c, "保存并应用").OnClick(func() {
			if err := draft.Validate(); err != nil {
				savedProblem = err.Error()
				return
			}
			next := w.settings
			next.Screenshots = draft
			if err := config.Save(path, next); err != nil {
				savedProblem = err.Error()
				return
			}
			w.settings = next
			w.bindScreenshots()
		})
	}, 760, 320)
	click := func(s string) {
		t.Helper()
		if err := app.Click(s); err != nil {
			t.Fatal(err)
		}
	}
	exists := func(s string) bool { _, ok := app.Find(s); return ok }
	assertText := func(s string) {
		t.Helper()
		if !exists(s) {
			t.Fatalf("missing %q", s)
		}
	}
	saved := func() config.ScreenshotShortcuts {
		t.Helper()
		s, err := config.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		return s.Screenshots
	}
	region := func() { t.Helper(); click("区域截图快捷键：" + screenshotShortcutLabel(draft.Region)) }
	display := func() {
		t.Helper()
		click("全屏截图（主显示器）快捷键：" + screenshotShortcutLabel(draft.Display))
	}
	if runtime.GOOS == "darwin" && (screenshotShortcutLabel(draft.Region) != "⌃⌘4" || screenshotShortcutLabel(draft.Display) != "⌃⌘3") {
		t.Fatalf("default labels: %+v", draft)
	}
	assertText("已注册")
	region()
	assertText("请按下新的快捷键…")
	assertText("录制新快捷键时暂停")
	if !w.shots.hotKeys.suspended {
		t.Fatal("recording did not suspend shortcuts")
	}
	app.Key(ui.Ctrl|ui.Super, ui.Key5)
	assertText("保存后生效")
	if draft.Region != "ctrl+meta+5" || w.shots.hotKeys.suspended {
		t.Fatalf("recorded %+v", draft)
	}
	click("保存并应用")
	assertText("已被其他应用或系统占用，请更换")
	if got := saved(); got != draft {
		t.Fatalf("saved %+v", got)
	}
	for _, tc := range []struct {
		mods    ui.Modifiers
		key     ui.Key
		problem string
	}{
		{ui.Ctrl | ui.Super, ui.Key3, "不能相同"},
		{ui.Super, ui.KeySpace, "系统保留"},
		{ui.Ctrl | ui.Shift | ui.Super, ui.Key4, "系统保留"},
		{ui.Super, ui.KeyC, "常用按键冲突"},
		{ui.Ctrl, ui.KeyZ, "常用按键冲突"},
		{0, ui.KeyA, "必须包含"},
	} {
		region()
		app.Key(tc.mods, tc.key)
		err := draft.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.problem) {
			t.Fatalf("draft %+v: %v", draft, err)
		}
		assertText(err.Error())
		click("保存并应用")
		if savedProblem != err.Error() || saved().Region != "ctrl+meta+5" {
			t.Fatalf("invalid shortcut persisted or wrong error %q", savedProblem)
		}
	}
	region()
	app.Key(0, ui.KeyEscape)
	if draft.Region != "a" || w.shots.hotKeys.suspended || exists("请按下新的快捷键…") {
		t.Fatalf("escape: %+v", draft)
	}
	region()
	app.Key(ui.Ctrl|ui.Super, ui.Key4)
	click("停用全屏截图（主显示器）快捷键")
	click("保存并应用")
	assertText("已停用")
	if got := saved(); got != (config.ScreenshotShortcuts{Region: config.DefaultScreenshotRegion}) {
		t.Fatalf("saved %+v", got)
	}
	display()
	app.Key(ui.Ctrl|ui.Super, ui.KeyF9)
	click("保存并应用")
	assertText("当前系统不支持此快捷键")
	display()
	app.Key(0, ui.KeyBackspace)
	if draft.Display != "" || w.shots.hotKeys.suspended {
		t.Fatalf("backspace: %+v", draft)
	}
	region()
	app.SetFocused(false)
	if w.shots.hotKeys.suspended || w.shots.recording != "" {
		t.Fatal("window blur did not stop recording")
	}
	app.SetFocused(true)
	region()
	click("其他设置")
	if w.shots.hotKeys.suspended || w.shots.recording != "" || w.shots.hotKeys.region.acc == "" || w.shots.hotKeys.display.err == nil {
		t.Fatalf("after leaving: %+v", w.shots.hotKeys)
	}
}
