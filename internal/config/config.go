package config

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const (
	ProtocolSSH     = "ssh"
	AuthInteractive = "interactive"
	AuthKey         = "key"
	AuthPassword    = "password"
)

type Profile struct {
	Label        string `json:"label"`
	Host         string `json:"host"`
	User         string `json:"user,omitempty"`
	Port         int    `json:"port"`
	Color        string `json:"color"`
	Protocol     string `json:"protocol,omitempty"`
	Auth         string `json:"auth,omitempty"`
	IdentityPath string `json:"identity_path,omitempty"`
	CredentialID string `json:"credential_id,omitempty"` // random local Keychain item locator, not a secret
}

func (p Profile) AuthMethod() string {
	if p.Auth == "" {
		return AuthInteractive // settings and backups from before per-host auth
	}
	return p.Auth
}

// SameEndpoint is intentionally independent of the label, color and credential locator.
func (p Profile) SameEndpoint(other Profile) bool {
	return p.Host == other.Host && p.Port == other.Port && p.User == other.User
}

const (
	CursorBlock     = "block"
	CursorBar       = "bar"
	CursorUnderline = "underline"
)

const MaxCornerRadius = 16

type Settings struct {
	CornerRadius    int             `json:"corner_radius"`
	CopyOnSelect    bool            `json:"copy_on_select"`
	RightClickPaste bool            `json:"right_click_paste"`
	LineNumbers     bool            `json:"line_numbers"`
	CursorBlink     bool            `json:"cursor_blink"`
	CursorStyle     string          `json:"cursor_style"`
	LightTheme      TerminalTheme   `json:"light_theme"`
	DarkTheme       TerminalTheme   `json:"dark_theme"`
	CustomThemes    []TerminalTheme `json:"custom_themes,omitempty"`
	Version         int             `json:"version"`
	Appearance      string          `json:"appearance"`
	Font            string          `json:"font"`
	Size            int             `json:"size"`
	Profiles        []Profile       `json:"profiles"`
}

func Defaults() Settings {
	return Settings{Version: 1, CornerRadius: 6, Appearance: "system", Font: "Menlo", Size: 14, Profiles: []Profile{},
		RightClickPaste: true, CursorBlink: true, CursorStyle: CursorBlock, LightTheme: lightPresets[0], DarkTheme: darkPresets[0]}
}

var hostName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
var userName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9._-]*$`)
var color = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
var credentialID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func validText(s string) bool {
	return len(s) <= 160 && strings.TrimSpace(s) != "" && strings.IndexFunc(s, unicode.IsControl) < 0
}
func (p Profile) Validate() error {
	switch {
	case !validText(p.Label):
		return errors.New("请输入有效的连接名称")
	case len(p.Host) > 253 || (!hostName.MatchString(p.Host) && net.ParseIP(p.Host) == nil):
		return errors.New("请输入有效的主机名或 IP 地址")
	case p.User != "" && !userName.MatchString(p.User):
		return errors.New("用户名格式无效")
	case p.Port < 1 || p.Port > 65535:
		return errors.New("端口必须介于 1 和 65535 之间")
	case !color.MatchString(p.Color):
		return errors.New("颜色格式应为 #RRGGBB")
	case p.Protocol != "" && p.Protocol != ProtocolSSH:
		return errors.New("目前仅支持 SSH 协议")
	}
	switch p.AuthMethod() {
	case AuthInteractive:
		if p.IdentityPath != "" || p.CredentialID != "" {
			return errors.New("交互式认证不应包含已保存的凭据")
		}
	case AuthKey:
		// OpenSSH expands % tokens and ${ENV} in IdentityFile even when argv
		// is direct. Require a literal path, with no such substitutions.
		if len(p.IdentityPath) > 4096 || !filepath.IsAbs(p.IdentityPath) || strings.Contains(p.IdentityPath, "%") || strings.Contains(p.IdentityPath, "${") || strings.IndexFunc(p.IdentityPath, unicode.IsControl) >= 0 || p.CredentialID != "" {
			return errors.New("请选择私钥文件或输入有效的绝对路径")
		}
	case AuthPassword:
		if p.User == "" {
			return errors.New("使用钥匙串密码时必须填写用户名")
		}
		if p.IdentityPath != "" || !credentialID.MatchString(p.CredentialID) {
			return errors.New("缺少有效的本地钥匙串记录")
		}
	default:
		return errors.New("认证方式无效")
	}
	return nil
}

// Command passes arguments directly to OpenSSH, never through a shell.
func (p Profile) Command() ([]string, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if p.AuthMethod() == AuthPassword {
		return nil, errors.New("钥匙串密码不能通过 OpenSSH 命令传递")
	}
	a := []string{"/usr/bin/ssh", "-p", strconv.Itoa(p.Port)}
	if p.AuthMethod() == AuthKey {
		// Disable SSH config for this mode so configured IdentityFile entries
		// cannot also be tried. The sentinel prevents implicit default keys if
		// OpenSSH cannot access the provided -i file.
		a = append(a, "-F", "/dev/null", "-o", "IdentitiesOnly=yes", "-o", "PreferredAuthentications=publickey", "-i", p.IdentityPath, "-o", "IdentityFile=none")
	}
	if p.User != "" {
		a = append(a, "-l", p.User)
	}
	return append(a, "--", p.Host), nil
}
func validateProfiles(ps []Profile) error {
	seen := map[string]bool{}
	for _, p := range ps {
		if err := p.Validate(); err != nil {
			return err
		}
		if seen[p.Label] {
			return fmt.Errorf("连接名称重复：%s", p.Label)
		}
		seen[p.Label] = true
	}
	return nil
}
func (s Settings) Validate() error {
	if s.Version != 1 {
		return errors.New("配置文件版本不受支持")
	}
	if s.CornerRadius < 0 || s.CornerRadius > MaxCornerRadius {
		return errors.New("界面圆角范围为 0–16 pt")
	}
	switch s.Appearance {
	case "system", "light", "dark":
	default:
		return errors.New("不支持的外观模式")
	}
	if !validText(s.Font) || s.Size < 8 || s.Size > 72 {
		return errors.New("请输入字体名称，字号范围为 8–72 pt")
	}
	switch s.CursorStyle {
	case CursorBlock, CursorBar, CursorUnderline:
	default:
		return errors.New("不支持的光标形状")
	}
	if err := s.LightTheme.Validate(); err != nil {
		return fmt.Errorf("浅色终端主题：%w", err)
	}
	if err := s.DarkTheme.Validate(); err != nil {
		return fmt.Errorf("深色终端主题：%w", err)
	}
	if err := validateCustomThemes(s.CustomThemes); err != nil {
		return err
	}
	return validateProfiles(s.Profiles)
}
