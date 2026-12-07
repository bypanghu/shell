package workspace

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo/ui"
)

// Exercise the actual window content without registering global shortcuts,
// recording the desktop, or contacting any SSH host.
func TestWorkspaceNavigation(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	w := loadWorkspace(t.TempDir(), nil)
	t.Cleanup(w.close)
	w.openLocal()
	original := w.active
	if original == nil {
		t.Fatalf("failed to start Local Shell: %v", w.messages)
	}
	app := ui.NewTester(w.layout, 960, 680)
	click := func(label string) {
		t.Helper()
		if err := app.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	click("主机")
	if w.page != "profiles" {
		t.Fatalf("after clicking 主机: page %q", w.page)
	}
	app.Key(ui.Cmd, ui.KeyComma)
	if w.page != "settings" {
		t.Fatalf("after settings shortcut: page %q", w.page)
	}
	if runtime.GOOS == "darwin" {
		if !app.HasText("登录时自动启动") {
			t.Fatal("missing login preference")
		}
		icon, ok := app.AccessByRole(ui.RoleSwitch, "在菜单栏显示图标")
		if !ok || icon.Offscreen {
			t.Fatal("missing menu bar switch")
		}
		r := icon.Bounds
		app.ClickAt(r.X+r.W/2, r.Y+r.H/2)
		if !w.prefs.draft.showMenuBarIcon || w.settings.ShowMenuBarIcon {
			t.Fatal("menu bar preference must remain a draft before saving")
		}
		click("还原更改")
		if w.prefs.draft.showMenuBarIcon {
			t.Fatal("discard did not restore the menu bar preference")
		}
		app.ClickAt(r.X+r.W/2, r.Y+r.H/2)
		click("保存并应用")
		stored, err := config.Load(w.path)
		if err != nil || !stored.ShowMenuBarIcon || w.prefs.draft != w.prefs.saved {
			t.Fatalf("menu bar preference was not saved: %v", err)
		}
	}
	click("终端行为")
	if !app.HasText("本地 Shell") {
		t.Fatal("missing terminal preferences")
	}
	click("截图")
	if !app.HasText("截图快捷键") {
		t.Fatal("missing screenshot shortcuts")
	}
	click("通用")
	if !app.HasText("窗口外观") {
		t.Fatal("missing general preferences")
	}
	click("终端")
	if w.page != "" || w.active != original || len(w.sessions) != 1 {
		t.Fatal("page navigation replaced the local session")
	}
	click("新建本地会话")
	if len(w.sessions) != 2 || w.active == original {
		t.Fatal("new-session button did not open an independent terminal")
	}
}

func TestWorkspaceKeepsConfigAcrossMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dev.cyros.shell", "settings.json")
	s := config.Defaults()
	s.Font = "Monaco"
	s.Size = 21
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}
	w := loadWorkspace(dir, nil)
	if w.path != path || w.settings.Font != s.Font || w.settings.Size != s.Size || !bytes.Equal(w.unlockKey, config.DeriveAppUnlockKey(path)) {
		t.Fatal("configuration path, font or encryption key changed")
	}
	broken := []byte("{broken")
	if err := os.WriteFile(path, broken, 0600); err != nil {
		t.Fatal(err)
	}
	w = loadWorkspace(dir, nil)
	if w.loadErr == nil || w.saveSettings(s) == nil {
		t.Fatal("corrupt config was not protected")
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, broken) {
		t.Fatalf("corrupt config overwritten: %q, %v", got, err)
	}
}
