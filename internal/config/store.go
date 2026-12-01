package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const maxBytes = 1 << 20

func readBounded(r io.Reader, limit int64, tooLarge string) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err == nil && int64(len(b)) > limit {
		return nil, errors.New(tooLarge)
	}
	return b, err
}

func decode(r io.Reader, dest any) error {
	b, err := readBounded(r, maxBytes, "配置文件超过 1 MiB")
	if err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err = d.Decode(dest); err != nil {
		return err
	}
	if err = d.Decode(new(any)); err != io.EOF {
		return errors.New("JSON 文件尾部包含多余内容")
	}
	return nil
}
func Load(path string) (Settings, error) {
	s := Defaults()
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	defer f.Close()
	// Default optional fields before decoding older files, preserving explicit false.
	// Accept the retired style keys without interpreting their values.
	// Appearance was also ignored for a time; migrate its known values only.
	loaded := struct {
		Settings
		Appearance         json.RawMessage `json:"appearance"`
		LegacyPrimary      json.RawMessage `json:"primary"`
		LegacyCornerRadius json.RawMessage `json:"corner_radius"`
		LegacyLightTheme   json.RawMessage `json:"light_theme"`
		LegacyDarkTheme    json.RawMessage `json:"dark_theme"`
		LegacyCustomThemes json.RawMessage `json:"custom_themes"`
	}{Settings: Defaults()}
	loaded.Version, loaded.Font, loaded.Size, loaded.Profiles = 0, "", 0, nil
	if err := decode(f, &loaded); err != nil {
		return s, err
	}
	var appearance string
	if len(loaded.Appearance) != 0 && json.Unmarshal(loaded.Appearance, &appearance) == nil && validAppearance(appearance) {
		loaded.Settings.Appearance = appearance
	}
	if err := loaded.Settings.Validate(); err != nil {
		return s, err
	}
	return loaded.Settings, nil
}
func Save(path string, s Settings) error {
	if err := s.Validate(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	if len(b)+1 > maxBytes {
		return errors.New("配置文件超过 1 MiB")
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".shell-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(b, '\n'))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// Deliberately list portable fields so new local credential fields can never
// accidentally appear in a backup.
type portableProfile struct {
	Label    string `json:"label"`
	Host     string `json:"host"`
	User     string `json:"user,omitempty"`
	Port     int    `json:"port"`
	Color    string `json:"color"`
	Protocol string `json:"protocol,omitempty"`
}

type backup[T any] struct {
	Version  int `json:"version"`
	Profiles []T `json:"profiles"`
}

// Continue to accept known local selectors added to old backups, but never
// interpret them. Unknown fields (including plaintext passwords) still fail.
type importedProfile struct {
	portableProfile
	IgnoredAuth              string             `json:"auth"`
	IgnoredIdentityPath      string             `json:"identity_path"`
	IgnoredCredentialID      string             `json:"credential_id"`
	IgnoredEncryptedPassword *EncryptedPassword `json:"encrypted_password"`
}

func Import(r io.Reader) ([]Profile, error) {
	var b backup[importedProfile]
	if err := decode(r, &b); err != nil {
		return nil, err
	}
	if b.Version != 1 || b.Profiles == nil {
		return nil, errors.New("不是受支持的 SSH 连接备份")
	}
	ps := make([]Profile, len(b.Profiles))
	for i, p := range b.Profiles {
		ps[i] = Profile{Label: p.Label, Host: p.Host, User: p.User, Port: p.Port, Color: p.Color, Protocol: p.Protocol}
	}
	if err := validateProfiles(ps); err != nil {
		return nil, err
	}
	return ps, nil
}

func Export(ps []Profile) ([]byte, error) {
	if err := validateProfiles(ps); err != nil {
		return nil, err
	}
	portable := make([]portableProfile, len(ps))
	for i, p := range ps {
		portable[i] = portableProfile{Label: p.Label, Host: p.Host, User: p.User, Port: p.Port, Color: p.Color, Protocol: p.Protocol}
	}
	return json.MarshalIndent(backup[portableProfile]{1, portable}, "", "  ")
}
