package config

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestProfileLocalAuthDoesNotCrossBackups(t *testing.T) {
	key, password := example(), example()
	key.Label, key.Auth, key.IdentityPath = "local key", AuthKey, filepath.Join(t.TempDir(), "id file")
	password.Label, password.Auth, password.CredentialID = "local password", AuthPassword, "1234567890abcdef1234567890abcdef"
	ps := []Profile{key, password}
	settings := Defaults()
	settings.Profiles = ps
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := Save(path, settings); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(path)
	if err != nil || !slices.Equal(loaded.Profiles, ps) {
		t.Fatalf("local authentication metadata was not restored: %v", err)
	}
	exported, err := Export(ps)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"auth":`, `"credential_id":`, `"identity_path":`, key.IdentityPath, password.CredentialID} {
		if bytes.Contains(exported, []byte(field)) {
			t.Fatalf("export contains local metadata field %q", field)
		}
	}
	// Simulate a hostile backup including precise credential metadata copied
	// from this machine, using the same SSH endpoint and login as the original.
	imported, err := json.Marshal(backup{1, ps})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Import(bytes.NewReader(imported))
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range got {
		if !p.SameEndpoint(ps[i]) || p.AuthMethod() != AuthInteractive || p.CredentialID != "" || p.IdentityPath != "" {
			t.Fatal("import allowed local authentication metadata")
		}
	}
	withSecret := strings.Replace(string(imported), `"auth":"password"`, `"auth":"password","password":"dummy"`, 1)
	if _, err := Import(strings.NewReader(withSecret)); err == nil {
		t.Fatal("accepted a plaintext password field")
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
