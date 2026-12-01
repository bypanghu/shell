package config

import (
	"encoding/json"
	strictjson "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// TerminalTheme contains terminal colors independent of the app's appearance and accent.
// Palette is in ANSI order: black, red, green, yellow, blue, magenta, cyan, white,
// followed by the bright variants in the same order.
type TerminalTheme struct {
	Name       string     `json:"name"`
	Background string     `json:"background"`
	Foreground string     `json:"foreground"`
	Cursor     string     `json:"cursor"`
	Selection  string     `json:"selection"`
	Palette    [16]string `json:"palette"`
}

func (t TerminalTheme) Validate() error {
	if !utf8.ValidString(t.Name) || !validText(t.Name) {
		return errors.New("请输入有效的终端主题名称")
	}
	for _, field := range []struct{ key, value string }{
		{"background", t.Background}, {"foreground", t.Foreground},
		{"cursor", t.Cursor}, {"selection", t.Selection},
	} {
		if !color.MatchString(field.value) {
			return fmt.Errorf("主题颜色 %s 必须使用 #RRGGBB 格式", field.key)
		}
	}
	for i, c := range t.Palette {
		if !color.MatchString(c) {
			return fmt.Errorf("主题颜色 palette[%d] 必须使用 #RRGGBB 格式", i)
		}
	}
	return nil
}

func validateCustomThemes(themes []TerminalTheme) error {
	seen := make(map[string]bool, len(themes))
	for _, theme := range themes {
		if err := theme.Validate(); err != nil {
			return fmt.Errorf("自定义终端主题：%w", err)
		}
		name := strings.TrimSpace(theme.Name)
		if seen[name] {
			return fmt.Errorf("终端主题名称重复：%s", name)
		}
		seen[name] = true
	}
	return nil
}

// UnmarshalJSON treats a theme as one complete value, even in settings seeded
// with defaults. The v2 decoder rejects duplicate keys and requires exactly
// 16 array elements instead of silently padding or truncating the palette.
func (t *TerminalTheme) UnmarshalJSON(data []byte) error {
	type plainTheme TerminalTheme
	var decoded plainTheme
	if err := strictjson.Unmarshal(data, &decoded, strictjson.RejectUnknownMembers(true)); err != nil {
		return err
	}
	*t = TerminalTheme(decoded)
	return nil
}

const (
	themeKind     = "terminal-theme"
	themeVersion  = 1
	maxThemeBytes = 64 << 10
)

type themeDocument struct {
	Kind    string        `json:"kind"`
	Version int           `json:"version"`
	Theme   TerminalTheme `json:"theme"`
}

// ImportTheme reads one portable terminal theme, not an app settings file or SSH backup.
func ImportTheme(r io.Reader) (TerminalTheme, error) {
	b, err := readBounded(r, maxThemeBytes, "终端主题文件超过 64 KiB")
	if err != nil {
		return TerminalTheme{}, err
	}
	var doc themeDocument
	if err := strictjson.Unmarshal(b, &doc, strictjson.RejectUnknownMembers(true)); err != nil {
		return TerminalTheme{}, fmt.Errorf("终端主题文件格式无效：%w", err)
	}
	if doc.Kind != themeKind || doc.Version != themeVersion {
		return TerminalTheme{}, errors.New("不是受支持的终端主题文件")
	}
	if err := doc.Theme.Validate(); err != nil {
		return TerminalTheme{}, err
	}
	return doc.Theme, nil
}

// ExportTheme serializes one theme without settings, appearance or profiles.
func ExportTheme(theme TerminalTheme) ([]byte, error) {
	if err := theme.Validate(); err != nil {
		return nil, err
	}
	b, err := json.MarshalIndent(themeDocument{Kind: themeKind, Version: themeVersion, Theme: theme}, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
