package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReferencePalette(t *testing.T) {
	p := CurrentPalette()
	for _, tt := range []struct{ role, got, want string }{
		{"shell", p.Shell, "#161816"}, {"panel", p.Panel, "#1E201D"},
		{"terminal", p.Terminal, "#1E201D"}, {"border", p.Border, "#4E534C"},
		{"text", p.Text, "#D7DAD3"}, {"muted", p.Muted, "#B3B9AE"},
		{"gold", p.Gold, "#FFDA4D"}, {"active ink", p.ActiveInk, "#211D10"},
	} {
		if tt.got != tt.want {
			t.Errorf("%s = %s, want %s", tt.role, tt.got, tt.want)
		}
	}
	for _, hex := range append([]string{p.Control, p.Selected, p.GoldHover, p.GoldPressed, p.TerminalSelection}, p.ANSI[:]...) {
		if !color.MatchString(hex) {
			t.Errorf("invalid palette color: %q", hex)
		}
	}
	want := p
	p.Gold, p.ANSI[0] = "#000000", "#000000"
	if got := CurrentPalette(); got != want {
		t.Fatalf("palette changed after mutating a copy: %+v", got)
	}
}

func TestLegacyStyleMigration(t *testing.T) {
	p := Profile{Label: "开发机", Host: "example.net", User: "dev", Port: 2222,
		Color: "#2399EE", Protocol: ProtocolSSH, Auth: AuthPassword, CredentialID: "0123456789abcdef0123456789abcdef"}
	want := Settings{Version: 1, Appearance: AppearanceLight, Font: "Monaco", Size: 18, CopyOnSelect: true, RightClickPaste: false,
		LineNumbers: true, CursorBlink: false, CursorStyle: CursorBar, Profiles: []Profile{p}}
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
