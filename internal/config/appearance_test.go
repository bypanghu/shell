package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"primary":"#FFCC66","font":"Menlo","size":14,"profiles":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil || s.Appearance != "system" {
		t.Fatalf("legacy settings: %+v, %v", s, err)
	}
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	s.Appearance = "dark"
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	s.Appearance = "sepia"
	if err := Save(path, s); err == nil {
		t.Fatal("invalid appearance saved")
	}
	s, err = Load(path)
	if err != nil || s.Appearance != "dark" {
		t.Fatal(s.Appearance, err)
	}
}
