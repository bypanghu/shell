package workspace

import (
	"path/filepath"
	"testing"
	"time"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo/ui"
)

func TestMyGoHostEditor(t *testing.T) {
	w := &workspace{settings: config.Defaults(), path: filepath.Join(t.TempDir(), "settings.json")}
	app := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().AlignItems(ui.Stretch).Children(func() { w.profilesPage(c) })
		w.hostOverlay(c)
	}, 800, 500)
	click := func(label string) {
		t.Helper()
		if err := app.Click(label); err != nil {
			t.Fatalf("click %q: %v (texts: %v)", label, err, app.Texts())
		}
		app.Advance(time.Second)
	}
	clickField := func(label string) {
		t.Helper()
		r, ok := app.Find(label)
		if !ok {
			t.Fatalf("missing field %q", label)
		}
		app.ClickAt(r.X+r.W/2, r.Y+r.H+16)
		app.Advance(time.Second)
	}
	click("添加第一台主机")
	d := w.profilesUI.editor
	if d == nil || !app.Focused("连接名称") {
		t.Fatal("new editor should focus the connection name")
	}
	title, ok := app.Find("新建 SSH 连接")
	if !ok || title.X < 70 || title.Y < 0 {
		t.Fatalf("dialog header not inside centered panel: %v", title)
	}
	app.ClickAt(5, 5)
	if w.profilesUI.editor != d {
		t.Fatal("backdrop dismissed the draft")
	}
	app.Type("Development")
	if d.label != "Development" {
		t.Fatalf("name = %q", d.label)
	}
	click("保存")
	if w.profilesUI.editor != d || len(w.settings.Profiles) != 0 {
		t.Fatal("an untested draft must not save")
	}
	clickField("标签颜色")
	if !app.HasText("Opacity") {
		t.Fatal("color well should open its picker")
	}
	app.Key(0, ui.KeyEscape)
	if app.HasText("Opacity") || w.profilesUI.editor != d {
		t.Fatal("Escape should only close the color picker")
	}
	click("测试连接")
	if d.diagnostic == nil || !app.HasText("测试主机连接") {
		t.Fatal("invalid draft should open diagnostic")
	}
	app.Key(0, ui.KeyEscape)
	if d.diagnostic != nil || w.profilesUI.editor != d {
		t.Fatal("Escape should only close the diagnostic")
	}
	clickField("认证方式")
	click("配置加密密码")
	if d.method != config.AuthConfigPassword || !app.HasText("SSH 密码") {
		t.Fatal("selecting encrypted auth should reveal the password field")
	}
	clickField("认证方式")
	app.Key(0, ui.KeyEscape)
	if w.profilesUI.editor != d {
		t.Fatal("Escape should close the open select first")
	}
	clickField("认证方式")
	click("交互式 SSH")
	if d.method != config.AuthInteractive || app.HasText("SSH 密码") {
		t.Fatal("switching back should hide the password field")
	}
	clickField("主机或 IP 地址")
	app.Type("example.com")
	d.tested = true // SSH protocol/auth results are covered in internal/auth.
	app.Frame()
	click("保存")
	if len(w.settings.Profiles) != 1 || w.settings.Profiles[0].Host != "example.com" || !app.HasText("Development") {
		t.Fatalf("saved list: %+v; texts: %v", w.settings.Profiles, app.Texts())
	}
	if !app.Focused("新建主机") {
		t.Fatal("closing a missing opener should focus the toolbar button")
	}
	click("编辑主机 Development")
	d = w.profilesUI.editor
	d.tested = true
	clickField("主机或 IP 地址")
	app.Type("a")
	if d.tested {
		t.Fatal("editing the endpoint must invalidate the completed test")
	}
	app.Key(0, ui.KeyEscape)
	if w.profilesUI.editor != nil || w.settings.Profiles[0].Host != "example.com" || !app.Focused("编辑主机 Development") {
		t.Fatal("Escape should discard changes and restore focus to the opener")
	}
}
