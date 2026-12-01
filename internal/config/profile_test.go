package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestProfileLocalAuthDoesNotCrossBackups(t *testing.T) {
	key, password := example(), example()
	key.Label, key.Auth, key.IdentityPath = "local key", AuthKey, filepath.Join(t.TempDir(), "id file")
	password.Label, password.Auth, password.CredentialID = "local password", AuthPassword, "1234567890abcdef1234567890abcdef"
	encrypted := example()
	encrypted.Label, encrypted.Auth = "encrypted password", AuthConfigPassword
	const sshSecret, phrase = "ssh-password-not-in-settings", "unlock-phrase-not-in-settings"
	var err error
	encrypted.EncryptedPassword, err = EncryptPassword(encrypted, []byte(sshSecret), []byte(phrase))
	if err != nil {
		t.Fatal(err)
	}
	ps := []Profile{key, password, encrypted}
	settings := Defaults()
	settings.Profiles = ps
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := Save(path, settings); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil || !reflect.DeepEqual(loaded.Profiles, ps) {
		t.Fatalf("local authentication metadata was not restored: %v", err)
	}
	settingsJSON, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{sshSecret, phrase} {
		if bytes.Contains(settingsJSON, []byte(secret)) {
			t.Fatal("settings contain a plaintext secret")
		}
	}
	exported, err := Export(ps)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"auth":`, `"credential_id":`, `"identity_path":`, `"encrypted_password":`, key.IdentityPath, password.CredentialID, encrypted.EncryptedPassword.Ciphertext, sshSecret, phrase} {
		if bytes.Contains(exported, []byte(field)) {
			t.Fatalf("export contains local metadata field %q", field)
		}
	}
	// Simulate a hostile backup including precise credential metadata copied
	// from this machine, using the same SSH endpoint and login as the original.
	imported, err := json.Marshal(backup[Profile]{1, ps})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Import(bytes.NewReader(imported))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(ps) {
		t.Fatal("import dropped a connection")
	}
	for i, p := range got {
		want := ps[i]
		want.Auth, want.IdentityPath, want.CredentialID, want.EncryptedPassword = "", "", "", nil
		if p != want || p.AuthMethod() != AuthInteractive {
			t.Fatal("import allowed local authentication metadata or changed portable fields")
		}
	}
	for _, field := range []string{"password", "passphrase"} {
		withSecret := strings.Replace(string(imported), `"auth":"password"`, `"auth":"password","`+field+`":"dummy"`, 1)
		if _, err := Import(strings.NewReader(withSecret)); err == nil {
			t.Fatalf("accepted a plaintext %s field", field)
		}
	}
}

func TestProfileExplicitAuthenticationArguments(t *testing.T) {
	p := example()
	p.Auth, p.IdentityPath = AuthKey, filepath.Join(t.TempDir(), "id file")
	a, err := p.Command()
	if err != nil || !slices.Contains(a, p.IdentityPath) || !slices.Contains(a, "IdentitiesOnly=yes") || !slices.Contains(a, "IdentityFile=none") {
		t.Fatal("missing explicit SSH identity options", err)
	}
	for _, path := range []string{"relative", "/tmp/%h", "/tmp/${HOME}", "/tmp/line\nbreak"} {
		p.IdentityPath = path
		if _, err := p.Command(); err == nil {
			t.Fatal("accepted unsafe identity path")
		}
	}
	p.Auth, p.IdentityPath, p.CredentialID = AuthPassword, "", "1234567890abcdef1234567890abcdef"
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Command(); err == nil {
		t.Fatal("password authentication could launch a subprocess")
	}
}
