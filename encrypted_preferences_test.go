package main

import (
	"reflect"
	"testing"

	"cyros.com/shell/internal/config"
)

// Appearance and SSH profiles share one settings file. An unrelated preference
// save must preserve the encrypted credential, not treat it as a portable backup.
func TestAppearanceSavePreservesEncryptedHost(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("SHELL", "/bin/sh")
	path := preferencesPath(t)
	host := config.Profile{Label: "Test", Host: "example.test", Port: 22, User: "dev", Color: "#779966", Auth: config.AuthConfigPassword}
	sealed, err := config.EncryptPassword(host, []byte("test SSH password"), []byte("test unlock passphrase"))
	if err != nil {
		t.Fatal(err)
	}
	host.EncryptedPassword = sealed
	s := config.Defaults()
	s.Profiles = []config.Profile{host}
	if err := config.Save(path, s); err != nil {
		t.Fatal(err)
	}
	_, prefs := openPreferences(t)
	prefs.Press("id:theme-picker")
	prefs.Press("role:option 深色")
	prefs.Press("role:button 保存并应用")
	got := loadPreferences(t, path)
	if got.Appearance != config.AppearanceDark || !reflect.DeepEqual(got.Profiles, s.Profiles) {
		t.Fatal("saving appearance changed the encrypted host")
	}
}
