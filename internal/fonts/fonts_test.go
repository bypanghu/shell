package fonts_test

import (
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"cyros.com/shell/internal/fonts"
)

func TestFamilies(t *testing.T) {
	families, err := fonts.Families()
	if err != nil {
		t.Fatal(err)
	}
	if len(families) == 0 {
		t.Fatal("Families returned no font families")
	}
	if runtime.GOOS != "darwin" {
		if !slices.Equal(families, []string{"monospace"}) {
			t.Fatalf("Families = %q, want [\"monospace\"]", families)
		}
		return
	}

	if slices.Equal(families, []string{"monospace"}) {
		t.Fatal("Families returned the fallback instead of installed macOS fonts")
	}

	// Check the installed list without assuming a particular font is installed.
	for i, family := range families {
		if strings.TrimSpace(family) == "" || !utf8.ValidString(family) {
			t.Errorf("invalid family name %q", family)
		}
		if i > 0 && families[i-1] >= family {
			t.Errorf("family names are not strictly increasing: %q, %q", families[i-1], family)
		}
	}
}
