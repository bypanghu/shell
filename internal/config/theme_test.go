package config

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReferencePalette(t *testing.T) {
	for _, tc := range []struct {
		palette                       func() Palette
		accent, selected, selectedInk string
	}{
		{LightPalette, "#4F46E5", "#E9E9EE", "#1C1C21"},
		{CurrentPalette, "#A5B4FC", "#36363D", "#EDEDF1"},
	} {
		p := tc.palette()
		if p.Accent != tc.accent || p.Selected != tc.selected || p.SelectedInk != tc.selectedInk {
			t.Errorf("incorrect Magpie interaction roles: %+v", p)
		}
		for _, hex := range append([]string{p.Shell, p.Panel, p.Terminal, p.Border, p.Text, p.Muted, p.Control, p.AccentInk, p.Hover, p.Pressed, p.TerminalSelection}, p.ANSI[:]...) {
			if !color.MatchString(hex) {
				t.Errorf("invalid palette color: %q", hex)
			}
		}
		want := p
		p.Accent, p.ANSI[0] = "#000000", "#000000"
		if got := tc.palette(); got != want {
			t.Fatalf("palette changed after mutating a copy: %+v", got)
		}
	}
}

func TestLegacyStyleMigration(t *testing.T) {
	p := Profile{Label: "开发机", Host: "example.net", User: "dev", Port: 2222,
		Color: "#2399EE", Protocol: ProtocolSSH, Auth: AuthPassword, CredentialID: "0123456789abcdef0123456789abcdef"}
	want := Settings{Version: 1, Appearance: AppearanceLight, Accent: DefaultAccent, Font: "Monaco", Size: 18, CopyOnSelect: true, RightClickPaste: false,
		LineNumbers: true, CursorBlink: false, CursorStyle: CursorBar, Profiles: []Profile{p},
		Screenshots:      ScreenshotShortcuts{Region: DefaultScreenshotRegion, Display: DefaultScreenshotDisplay},
		ScreenshotOutput: DefaultScreenshotOutput()}
	const legacy = `{
		"version":1, "font":"Monaco", "size":18,
		"copy_on_select":true, "right_click_paste":false, "line_numbers":true,
		"cursor_blink":false, "cursor_style":"bar",
		"profiles":[{"label":"开发机", "host":"example.net", "user":"dev", "port":2222,
			"color":"#2399EE", "protocol":"ssh", "auth":"password", "credential_id":"0123456789abcdef0123456789abcdef"}],
		"appearance":"light", "primary":"#FA9B37", "corner_radius":0,
		"light_theme":{"name":"Unused","palette":["#000000"]},
		"dark_theme":null, "custom_themes":[{"some_legacy_key":"unused"}]
	}`
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil || !reflect.DeepEqual(s, want) {
		t.Fatalf("legacy load = %+v, %v; want %+v", s, err, want)
	}
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if got := string(fields["appearance"]); got != `"light"` {
		t.Errorf("saved appearance = %s, want light", got)
	}
	for _, key := range []string{"primary", "corner_radius", "light_theme", "dark_theme", "custom_themes"} {
		if _, ok := fields[key]; ok {
			t.Errorf("saved settings retained legacy style key %q", key)
		}
	}
	if got, err := Load(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("reloaded settings = %+v, %v; want %+v", got, err, want)
	}
}

func TestOlderSettingsDefaultOptionalPreferences(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	const minimal = `{"version":1,"primary":"#FA9B37","font":"Monaco","size":18,"profiles":[]}`
	if err := os.WriteFile(path, []byte(minimal), 0600); err != nil {
		t.Fatal(err)
	}
	want := Defaults()
	want.Font, want.Size = "Monaco", 18
	if got, err := Load(path); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("old settings = %+v, %v; want %+v", got, err, want)
	}
}

func TestAppearancePersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s, err := Load(path)
	if err != nil || s.Appearance != AppearanceSystem {
		t.Fatalf("missing settings appearance = %q, %v; want system", s.Appearance, err)
	}
	for _, mode := range []string{AppearanceLight, AppearanceDark, AppearanceSystem} {
		s.Appearance = mode
		if err := Save(path, s); err != nil {
			t.Fatalf("save %s: %v", mode, err)
		}
		if got, err := Load(path); err != nil || got.Appearance != mode {
			t.Fatalf("reload %s: got %q, %v", mode, got.Appearance, err)
		}
	}
	s.Appearance = "sepia"
	if err := Save(path, s); err == nil {
		t.Fatal("saved an invalid appearance")
	}
	if got, err := Load(path); err != nil || got.Appearance != AppearanceSystem {
		t.Fatalf("invalid save replaced the last saved appearance: %q, %v", got.Appearance, err)
	}
}

func TestAccentPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if s, err := Load(path); err != nil || s.Accent != DefaultAccent {
		t.Fatalf("missing settings accent = %q, %v; want %q", s.Accent, err, DefaultAccent)
	}
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	s.Accent = "green"
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	if got, err := Load(path); err != nil || got.Accent != "green" {
		t.Fatalf("reloaded accent = %q, %v; want green", got.Accent, err)
	}
	s.Accent = "sepia"
	if err := Save(path, s); err == nil {
		t.Fatal("saved an unknown accent")
	}
	if got, err := Load(path); err != nil || got.Accent != "green" {
		t.Fatalf("invalid save replaced the last saved accent: %q, %v", got.Accent, err)
	}
}

func TestWithAccent(t *testing.T) {
	// The derivation must reproduce the palette's own tuned indigo roles.
	if mixHex(LightPalette().Accent, "#000000", .1) != LightPalette().Hover || mixHex(LightPalette().Accent, "#000000", .2) != LightPalette().Pressed {
		t.Errorf("hover/pressed derivation disagrees with the palette: %s %s", mixHex(LightPalette().Accent, "#000000", .1), mixHex(LightPalette().Accent, "#000000", .2))
	}
	for _, a := range Accents {
		for _, tc := range []struct {
			dark bool
			base Palette
			hex  string
		}{{false, LightPalette(), a.Light}, {true, CurrentPalette(), a.Dark}} {
			p := tc.base.WithAccent(a.ID, tc.dark)
			if a.ID == DefaultAccent {
				if p != tc.base {
					t.Errorf("%s: the default accent must keep the palette's own roles", a.ID)
				}
				continue
			}
			if p.Accent != tc.hex {
				t.Errorf("%s dark=%v: accent = %q, want %q", a.ID, tc.dark, p.Accent, tc.hex)
			}
			for _, role := range []string{p.Accent, p.AccentInk, p.Hover, p.Pressed, p.TerminalSelection} {
				if !color.MatchString(role) {
					t.Errorf("%s dark=%v: invalid derived color %q", a.ID, tc.dark, role)
				}
			}
			wantInk := "#FFFFFF"
			if lightness(tc.hex) > 0.6 {
				wantInk = "#14142A"
			}
			if p.AccentInk != wantInk {
				t.Errorf("%s dark=%v: ink = %q, want %q", a.ID, tc.dark, p.AccentInk, wantInk)
			}
			if ratio := contrast(tc.hex, p.AccentInk); ratio < 4.5 {
				t.Errorf("%s dark=%v: ink %q on %s has contrast %.2f, below 4.5", a.ID, tc.dark, p.AccentInk, p.Accent, ratio)
			}
		}
	}
	for _, unknown := range []string{"", "sepia"} {
		if p := LightPalette().WithAccent(unknown, false); p != LightPalette() {
			t.Errorf("unknown accent %q changed the palette", unknown)
		}
	}
}

// contrast is the WCAG ratio of two #RRGGBB colors.
func contrast(a, b string) float64 {
	luminance := func(hex string) float64 {
		r, g, b := channels(hex)
		line := func(c float64) float64 {
			c /= 255
			if c <= 0.03928 {
				return c / 12.92
			}
			return math.Pow((c+0.055)/1.055, 2.4)
		}
		return 0.2126*line(r) + 0.7152*line(g) + 0.0722*line(b)
	}
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestIgnoredLegacyAppearanceDefaultsToSystem(t *testing.T) {
	for _, legacy := range []string{`"sepia"`, `""`, `null`, `{"mode":"light"}`} {
		t.Run(legacy, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			data := `{"version":1,"font":"Monaco","size":18,"profiles":[],"appearance":` + legacy + `}`
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			s, err := Load(path)
			if err != nil || s.Appearance != AppearanceSystem || s.Font != "Monaco" || s.Size != 18 {
				t.Fatalf("migration lost preferences or did not default appearance: %+v, %v", s, err)
			}
		})
	}
}

func TestLegacyStyleMigrationKeepsOtherSettingsStrict(t *testing.T) {
	const start = `{"version":1,"font":"Menlo","size":14,"profiles":[],"appearance":"system",`
	for name, fields := range map[string]string{
		"unknown key":     `"not_a_setting":true}`,
		"invalid cursor":  `"cursor_style":"beam"}`,
		"invalid font":    `"font":" "}`,
		"invalid profile": `"profiles":[{"label":"host","host":"example.net","port":22,"color":"gold"}]}`,
		"trailing JSON":   `"corner_radius":6}{}`,
		"broken JSON":     `"light_theme":{}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")
			if err := os.WriteFile(path, []byte(start+fields), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(path); err == nil {
				t.Error("loaded invalid settings")
			}
		})
	}
	// Settings compatibility must not leak into the portable SSH backup format.
	if _, err := Import(strings.NewReader(`{"version":1,"profiles":[],"appearance":"dark"}`)); err == nil {
		t.Error("accepted a settings-only key in an SSH backup")
	}
}

func TestCursorStyles(t *testing.T) {
	s := Defaults()
	for _, style := range []string{CursorBlock, CursorBar, CursorUnderline} {
		s.CursorStyle = style
		if err := s.Validate(); err != nil {
			t.Errorf("valid cursor style %q: %v", style, err)
		}
	}
}
