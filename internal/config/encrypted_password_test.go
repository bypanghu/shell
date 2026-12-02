package config

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

func TestEncryptedPasswordEndpointBinding(t *testing.T) {
	p := example()
	p.Host, p.Auth = "2001:db8::1", AuthConfigPassword
	password := []byte("example SSH credential\x00")
	phrase := []byte("distinct encryption passphrase")
	var err error
	p.EncryptedPassword, err = EncryptPassword(p, password, phrase)
	if err != nil {
		t.Fatal(err)
	}
	again, err := EncryptPassword(p, password, phrase)
	if err != nil {
		t.Fatal(err)
	}
	if again.Salt == p.EncryptedPassword.Salt || again.Nonce == p.EncryptedPassword.Nonce || again.Ciphertext == p.EncryptedPassword.Ciphertext {
		t.Fatal("encryption reused material")
	}
	p.Label, p.Color = "renamed", "#112233"
	got, err := DecryptPassword(p, phrase)
	defer clear(got)
	if err != nil || !bytes.Equal(got, password) {
		t.Fatalf("could not unlock renamed connection: %v", err)
	}
	if argv, err := p.Command(); err == nil || len(argv) != 0 {
		t.Fatal("encrypted password can be used with subprocess")
	}
	for name, change := range map[string]func(*Profile){
		"host":       func(q *Profile) { q.Host = "2001:db8::2" },
		"user":       func(q *Profile) { q.User = "other" },
		"port":       func(q *Profile) { q.Port++ },
		"salt":       func(q *Profile) { q.EncryptedPassword.Salt = again.Salt },
		"nonce":      func(q *Profile) { q.EncryptedPassword.Nonce = again.Nonce },
		"ciphertext": func(q *Profile) { q.EncryptedPassword.Ciphertext = again.Ciphertext },
	} {
		t.Run(name, func(t *testing.T) {
			q := p
			envelope := *p.EncryptedPassword
			q.EncryptedPassword = &envelope
			change(&q)
			if got, err := DecryptPassword(q, phrase); got != nil || !errors.Is(err, ErrPasswordUnlock) {
				t.Fatalf("modified record did not fail authentication: %v", err)
			}
		})
	}
	if got, err := DecryptPassword(p, []byte("wrong phrase")); got != nil || !errors.Is(err, ErrPasswordUnlock) {
		t.Fatalf("wrong passphrase did not fail authentication: %v", err)
	}
}

func TestEncryptedPasswordBounds(t *testing.T) {
	p := example()
	p.Auth = AuthConfigPassword
	phrase := []byte("test passphrase")
	for _, tc := range []struct{ password, phrase []byte }{
		{nil, phrase}, {bytes.Repeat([]byte("x"), MaxSSHPasswordBytes+1), phrase},
		{[]byte("ssh"), nil}, {[]byte("ssh"), bytes.Repeat([]byte("x"), MaxPassphraseBytes+1)},
		{phrase, phrase},
	} {
		if _, err := EncryptPassword(p, tc.password, tc.phrase); err == nil {
			t.Fatal("invalid secret accepted")
		}
	}
	valid := EncryptedPassword{
		Version:    passwordVersion,
		Salt:       passwordEncoding.EncodeToString(make([]byte, saltBytes)),
		Nonce:      passwordEncoding.EncodeToString(make([]byte, nonceBytes)),
		Ciphertext: passwordEncoding.EncodeToString(make([]byte, tagBytes+1)),
	}
	if err := (&valid).validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Profile){
		"auth":     func(q *Profile) { q.Auth = AuthInteractive },
		"identity": func(q *Profile) { q.IdentityPath = "/tmp/id" },
		"keychain": func(q *Profile) { q.CredentialID = "0123456789abcdef0123456789abcdef" },
		"username": func(q *Profile) { q.User = "" },
		"missing":  func(q *Profile) { q.EncryptedPassword = nil },
		"version":  func(q *Profile) { q.EncryptedPassword.Version++ },
		"salt":     func(q *Profile) { q.EncryptedPassword.Salt = "AA" },
		"nonce":    func(q *Profile) { q.EncryptedPassword.Nonce = strings.Repeat("!", 16) },
		"short ciphertext": func(q *Profile) {
			q.EncryptedPassword.Ciphertext = passwordEncoding.EncodeToString(make([]byte, tagBytes))
		},
		"long ciphertext": func(q *Profile) {
			q.EncryptedPassword.Ciphertext = passwordEncoding.EncodeToString(make([]byte, tagBytes+MaxSSHPasswordBytes+1))
		},
	} {
		t.Run(name, func(t *testing.T) {
			q := p
			envelope := valid
			q.EncryptedPassword = &envelope
			change(&q)
			if err := q.Validate(); err == nil {
				t.Fatal("invalid profile accepted")
			}
			if got, err := DecryptPassword(q, phrase); got != nil || err == nil {
				t.Fatal("invalid profile reached decryption")
			}
		})
	}
}

func TestDeriveAppUnlockKey(t *testing.T) {
	k1 := DeriveAppUnlockKey("/tmp/a/settings.json")
	k2 := DeriveAppUnlockKey("/tmp/a/settings.json")
	k3 := DeriveAppUnlockKey("/tmp/b/settings.json")
	if len(k1) != 32 {
		t.Fatalf("expected 32-byte key, got %d", len(k1))
	}
	if !bytes.Equal(k1, k2) {
		t.Fatal("unlock key must be deterministic for the same config path")
	}
	if bytes.Equal(k1, k3) {
		t.Fatal("unlock key should differ across config paths")
	}
}
