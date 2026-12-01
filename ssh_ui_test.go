package main

import (
	"reflect"
	"testing"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestEncryptedSSHHostEditor(t *testing.T) {
	if !auth.SecurePromptAvailable() {
		t.Skip("requires a platform with native secure text entry")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	path := preferencesPath(t)
	p := config.Profile{Label: "加密 SSH", Host: "fixture.invalid", User: "tester", Port: 22, Color: "#69B6AD", Protocol: config.ProtocolSSH, Auth: config.AuthConfigPassword}
	var err error
	// The app uses system secure sheets outside NSGo's inspector. Seed an
	// encrypted fixture instead of instrumenting the sheets or dialing SSH.
	p.EncryptedPassword, err = config.EncryptPassword(p, []byte("fixture-password"), []byte("fixture-unlock-phrase"))
	if err != nil {
		t.Fatal(err)
	}
	s := config.Defaults()
	s.Profiles = []config.Profile{p}
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}
	app := nsgotest.StartApp(t, application, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}), nsgotest.Size(1200, 760))
	app.Press("role:button 主机")
	app.Find("text:SSH · 密码（加密配置文件）")
	app.Press("id:edit-host-0")
	app.Find("id:encrypted-password-fields")
	app.Find("role:button 输入 SSH 密码…")
	app.Find("role:button 输入解锁口令…")
	app.Find("text:忘记解锁口令？请重新输入 SSH 密码并设置新口令。")
	app.Screenshot("ssh-encrypted-host-editor.png")

	readProfile := func() config.Profile { return loadPreferences(t, path).Profiles[0] }
	app.Clear("id:连接名称")
	app.Type("id:连接名称", "新名称")
	app.Press("role:button 保存主机")
	if got := readProfile(); got.Label != "新名称" || !reflect.DeepEqual(got.EncryptedPassword, p.EncryptedPassword) {
		t.Fatal("a metadata-only edit must preserve the original ciphertext")
	}

	for _, field := range []struct{ id, value string }{
		{"id:主机或 IP 地址", "different.invalid"},
		{"id:端口", "2222"},
		{"id:用户名（可留空）", "different"},
	} {
		app.Press("id:edit-host-0")
		app.Clear(field.id)
		app.Type(field.id, field.value)
		app.Press("role:button 保存主机")
		app.Find("id:host-editor-dialog")
		if msg := app.Find("id:host-editor-message").Text; msg != "主机、端口或用户名已更改，请为此连接重新输入 SSH 密码和解锁口令" {
			t.Fatalf("expected a re-encryption requirement, got %q", msg)
		}
		if got := readProfile(); !got.SameEndpoint(p) || !reflect.DeepEqual(got.EncryptedPassword, p.EncryptedPassword) {
			t.Fatal("an endpoint change without both secrets must not alter saved settings")
		}
		app.Press("role:button 取消")
	}

	app.Press("id:add-host")
	app.Press("id:认证方式")
	app.Press("role:option 密码（加密配置文件）")
	app.Type("id:连接名称", "未保存主机")
	app.Type("id:主机或 IP 地址", "another.invalid")
	app.Type("id:用户名（可留空）", "tester")
	app.Press("role:button 保存主机")
	app.Find("text:请输入 SSH 密码和单独的解锁口令")
	app.Press("role:button 取消")
	if len(loadPreferences(t, path).Profiles) != 1 {
		t.Fatal("a new encrypted profile must require both secrets")
	}

	app.Press("id:edit-host-0")
	app.Press("id:认证方式")
	app.Press("role:option 交互式")
	app.Press("role:button 保存主机")
	if got := readProfile(); got.AuthMethod() != config.AuthInteractive || got.EncryptedPassword != nil || got.CredentialID != "" {
		t.Fatal("switching auth must drop the saved encrypted credential")
	}
}
