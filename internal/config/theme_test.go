package config

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestThemePresets(t *testing.T) {
	defaults := Defaults()
	if defaults.LightTheme.Name != "baby-blue" || defaults.DarkTheme.Name != "baby-blue" || defaults.LightTheme.Background == defaults.DarkTheme.Background {
		t.Fatal("expected separate baby-blue appearance presets")
	}
	for _, dark := range []bool{false, true} {
		presets := ThemePresets(dark)
		if len(presets) < 2 {
			t.Fatalf("dark mode %v: not enough presets", dark)
		}
		want := Defaults().LightTheme
		if dark {
			want = Defaults().DarkTheme
		}
		if presets[0] != want {
			t.Errorf("first preset is not the default for dark=%v", dark)
		}
		names := make(map[string]bool)
		for _, theme := range presets {
			if err := theme.Validate(); err != nil {
				t.Fatalf("invalid preset %q: %v", theme.Name, err)
			}
			if names[theme.Name] {
				t.Errorf("duplicate preset name %q", theme.Name)
			}
			names[theme.Name] = true
		}
		presets[0].Palette[0] = "mutated"
		if ThemePresets(dark)[0] != want {
			t.Error("mutating returned presets changed the default")
		}
	}
}

func TestTerminalSettingsMigrationAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	legacy := `{"version":1,"appearance":"dark","primary":"#FA9B37","font":"Monaco","size":18,"profiles":[` +
		`{"label":"Work","host":"example.net","port":22,"color":"#2399EE"}]}`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.CopyOnSelect || !s.RightClickPaste || s.LineNumbers || !s.CursorBlink || s.CursorStyle != CursorBlock {
		t.Fatalf("legacy terminal preferences do not match previous behavior: %+v", s)
	}
	if s.LightTheme != Defaults().LightTheme || s.DarkTheme != Defaults().DarkTheme || len(s.CustomThemes) != 0 {
		t.Fatal("legacy settings did not pick up default themes and an empty custom library")
	}
	if s.Appearance != "dark" || s.Font != "Monaco" || s.Size != 18 || len(s.Profiles) != 1 || s.Profiles[0].Label != "Work" {
		t.Fatalf("migration changed existing preferences: %+v", s)
	}

	s.CopyOnSelect, s.RightClickPaste, s.LineNumbers, s.CursorBlink = true, false, true, false
	s.CursorStyle, s.LightTheme, s.DarkTheme = CursorBar, ThemePresets(false)[1], ThemePresets(true)[1]
	s.LightTheme.Selection = "#102030"
	libraryTheme := Defaults().DarkTheme
	libraryTheme.Name = "深海"
	libraryTheme.Palette[15] = "#023456"
	s.CustomThemes = []TerminalTheme{libraryTheme}
	if err := Save(path, s); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, s) {
		t.Fatalf("preferences did not round trip: %+v", got)
	}
}

func TestTerminalSettingsValidation(t *testing.T) {
	s := Defaults()
	for _, style := range []string{CursorBlock, CursorBar, CursorUnderline} {
		s.CursorStyle = style
		if err := s.Validate(); err != nil {
			t.Errorf("valid cursor style %q: %v", style, err)
		}
	}
	for _, change := range []func(*Settings){
		func(s *Settings) { s.CursorStyle = "beam" },
		func(s *Settings) { s.LightTheme.Foreground = "red" },
		func(s *Settings) { s.DarkTheme.Palette[15] = "#12345Z" },
		func(s *Settings) {
			invalid := s.DarkTheme
			invalid.Selection = "invalid"
			s.CustomThemes = []TerminalTheme{invalid}
		},
		func(s *Settings) {
			duplicate := s.DarkTheme
			duplicate.Name += " "
			s.CustomThemes = []TerminalTheme{s.DarkTheme, duplicate}
		},
	} {
		s := Defaults()
		change(&s)
		if err := s.Validate(); err == nil {
			t.Errorf("accepted invalid terminal settings: %+v", s)
		}
	}
	b, err := json.Marshal(Defaults())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	last := `"` + Defaults().LightTheme.Palette[15] + `"]`
	for _, malformed := range []string{
		strings.Replace(string(b), last, `"#FFFFFF","#FFFFFF"]`, 1),
		strings.Replace(string(b), last, `"#FFFFFF",null]`, 1),
		strings.Replace(string(b), `,`+last, `]`, 1),
		`{"version":1,"font":"Menlo","size":14,"light_theme":{}}`,
		`{"version":1,"font":"Menlo","size":14,"dark_theme":null}`,
	} {
		if err := os.WriteFile(path, []byte(malformed), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Errorf("loaded invalid theme in settings: %s", malformed)
		}
	}
}

func TestThemeRoundTripAndExample(t *testing.T) {
	f, err := os.Open(filepath.Join("..", "..", "examples", "solarized-dark.theme.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := ImportTheme(f)
	if err != nil || got != ThemePresets(true)[1] {
		t.Fatalf("example theme: %+v, %v", got, err)
	}
	got.Name = "自定义主题"
	got.Cursor = "#bAd123"
	b, err := ExportTheme(got)
	if err != nil {
		t.Fatal(err)
	}
	imported, err := ImportTheme(bytes.NewReader(b))
	if err != nil || imported != got {
		t.Fatalf("theme did not round trip: %+v, %v", imported, err)
	}
	if _, err := Import(bytes.NewReader(b)); err == nil {
		t.Fatal("imported a theme as an SSH backup")
	}
}

func TestImportThemeRejectsInvalidDocuments(t *testing.T) {
	theme := Defaults().LightTheme
	body, err := json.Marshal(theme)
	if err != nil {
		t.Fatal(err)
	}
	wrap := func(body string) string { return `{"kind":"terminal-theme","version":1,"theme":` + body + `}` }
	valid := wrap(string(body))
	last := `"` + theme.Palette[15] + `"]`
	settings, err := json.Marshal(Defaults())
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]string{
		"settings":               string(settings),
		"ssh backup":             `{"version":1,"profiles":[]}`,
		"bare theme":             string(body),
		"unsupported version":    strings.Replace(valid, `"version":1`, `"version":2`, 1),
		"wrong kind":             strings.Replace(valid, "terminal-theme", "settings", 1),
		"missing kind":           `{"version":1,"theme":` + string(body) + `}`,
		"multiple themes":        wrap(`[` + string(body) + `]`),
		"null theme":             wrap(`null`),
		"unknown property":       strings.Replace(valid, `"theme":`, `"profiles":[],"theme":`, 1),
		"duplicate version":      strings.Replace(valid, `"version":1`, `"version":2,"version":1`, 1),
		"duplicate palette":      strings.Replace(valid, `"palette":`, `"palette":[],"palette":`, 1),
		"unknown theme property": strings.Replace(valid, `"palette":`, `"font":"Menlo","palette":`, 1),
		"missing palette":        wrap(strings.Split(string(body), `,"palette":`)[0] + `}`),
		"short palette":          strings.Replace(valid, `,`+last, `]`, 1),
		"long palette":           strings.Replace(valid, last, `"#FFFFFF","#FFFFFF"]`, 1),
		"null palette":           wrap(strings.Split(string(body), `"palette":`)[0] + `"palette":null}`),
		"invalid color":          strings.Replace(valid, theme.Selection, theme.Selection+"AA", 1),
		"trailing JSON":          valid + ` {}`,
		"trailing garbage":       valid + ` garbage`,
		"oversized":              valid + strings.Repeat(" ", maxThemeBytes-len(valid)+1),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if got, err := ImportTheme(strings.NewReader(input)); err == nil || got != (TerminalTheme{}) {
				t.Fatalf("invalid import returned %+v, %v", got, err)
			}
		})
	}
	atLimit := valid + strings.Repeat(" ", maxThemeBytes-len(valid))
	if got, err := ImportTheme(strings.NewReader(atLimit)); err != nil || got != theme {
		t.Fatalf("rejected valid content at size limit: %+v, %v", got, err)
	}
}

func TestExportThemeRejectsInvalidValues(t *testing.T) {
	for _, change := range []func(*TerminalTheme){
		func(t *TerminalTheme) { t.Name = " " },
		func(t *TerminalTheme) { t.Name = "contains\x1bEsc" },
		func(t *TerminalTheme) { t.Name = strings.Repeat("a", 161) },
		func(t *TerminalTheme) { t.Name = "invalid\xff" },
		func(t *TerminalTheme) { t.Cursor = "#fff" },
		func(t *TerminalTheme) { t.Palette[0] = "" },
	} {
		theme := Defaults().DarkTheme
		change(&theme)
		if b, err := ExportTheme(theme); err == nil || b != nil {
			t.Errorf("exported invalid theme: %s, %v", b, err)
		}
	}
}
