package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCornerRadiusMigrationAndSquareCorners(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"version":1,"font":"Menlo","size":14}`), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil || s.CornerRadius != 6 {
		t.Fatalf("legacy radius: %d, %v", s.CornerRadius, err)
	}
	for _, radius := range []int{0, MaxCornerRadius} {
		s.CornerRadius = radius
		if err := Save(path, s); err != nil {
			t.Fatal(err)
		}
		stored, err := Load(path)
		if err != nil || stored.CornerRadius != radius {
			t.Fatalf("stored radius: %d, %v", stored.CornerRadius, err)
		}
	}
	for _, radius := range []int{-1, MaxCornerRadius + 1} {
		s.CornerRadius = radius
		if err := Save(path, s); err == nil {
			t.Fatalf("accepted radius %d", radius)
		}
	}
}
