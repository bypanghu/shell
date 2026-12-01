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
	// Ignore legacy "primary" from older settings files now that app accent is fixed in code.
	loaded := struct {
		Settings
		LegacyPrimary *string `json:"primary"`
	}{Settings: Defaults()}
	loaded.Version, loaded.Font, loaded.Size, loaded.Profiles = 0, "", 0, nil
	if err := decode(f, &loaded); err != nil {
		return s, err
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

type backup struct {
	Version  int       `json:"version"`
	Profiles []Profile `json:"profiles"`
}

func Import(r io.Reader) ([]Profile, error) {
	var b backup
	if err := decode(r, &b); err != nil {
		return nil, err
	}
	if b.Version != 1 || b.Profiles == nil {
		return nil, errors.New("不是受支持的 SSH 连接备份")
	}
	ps := portableProfiles(b.Profiles)
	if err := validateProfiles(ps); err != nil {
		return nil, err
	}
	return ps, nil
}

func Export(ps []Profile) ([]byte, error) {
	if err := validateProfiles(ps); err != nil {
		return nil, err
	}
	return json.MarshalIndent(backup{1, portableProfiles(ps)}, "", "  ")
}

// A backup cannot choose an identity on the importing device, even when
// someone adds local settings fields to the backup by hand. Both directions
// use a copy so they never modify the active local profiles.
func portableProfiles(ps []Profile) []Profile {
	out := make([]Profile, len(ps))
	for i, p := range ps {
		p.Auth, p.IdentityPath, p.CredentialID = "", "", ""
		out[i] = p
	}
	return out
}
