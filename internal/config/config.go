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
	ProtocolSSH        = "ssh"
	AuthInteractive    = "interactive"
	AuthKey            = "key"
	AuthPassword       = "password" // macOS Keychain
	AuthConfigPassword = "config_password"
)

type Profile struct {
	Label             string             `json:"label"`
	Host              string             `json:"host"`
	User              string             `json:"user,omitempty"`
	Port              int                `json:"port"`
	Color             string             `json:"color"`
	Protocol          string             `json:"protocol,omitempty"`
	Auth              string             `json:"auth,omitempty"`
	IdentityPath      string             `json:"identity_path,omitempty"`
	CredentialID      string             `json:"credential_id,omitempty"` // random local Keychain item locator, not a secret
	EncryptedPassword *EncryptedPassword `json:"encrypted_password,omitempty"`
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

const (
	AppearanceSystem = "system"
	AppearanceLight  = "light"
	AppearanceDark   = "dark"
)

func validAppearance(value string) bool {
	switch value {
	case AppearanceSystem, AppearanceLight, AppearanceDark:
		return true
	default:
		return false
	}
}

type Settings struct {
	LocalShell       string              `json:"local_shell,omitempty"` // empty follows the user's login shell
	Appearance       string              `json:"appearance"`
	ShowMenuBarIcon  bool                `json:"show_menu_bar_icon"`
	Accent           string              `json:"accent"` // an Accent ID
	CopyOnSelect     bool                `json:"copy_on_select"`
	RightClickPaste  bool                `json:"right_click_paste"`
	LineNumbers      bool                `json:"line_numbers"`
	CursorBlink      bool                `json:"cursor_blink"`
	CursorStyle      string              `json:"cursor_style"`
	Screenshots      ScreenshotShortcuts `json:"screenshots"`
	ScreenshotOutput ScreenshotOutput    `json:"screenshot_output"`
	Version          int                 `json:"version"`
	Font             string              `json:"font"`
	Size             int                 `json:"size"`
	Profiles         []Profile           `json:"profiles"`
}

func Defaults() Settings {
	return Settings{Version: 1, Appearance: AppearanceSystem, Accent: DefaultAccent, Font: "Menlo", Size: 14, Profiles: []Profile{},
		RightClickPaste: true, CursorBlink: true, CursorStyle: CursorBlock,
		Screenshots:      ScreenshotShortcuts{Region: DefaultScreenshotRegion, Display: DefaultScreenshotDisplay},
		ScreenshotOutput: DefaultScreenshotOutput()}
}

var hostName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)
var userName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9._-]*$`)
var color = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
var credentialID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func validText(s string) bool {
	return len(s) <= 160 && strings.TrimSpace(s) != "" && strings.IndexFunc(s, unicode.IsControl) < 0
}
func (p Profile) validateConnection() error {
	switch {
	case !validText(p.Label):
		return errors.New("请输入有效的连接名称")
	case len(p.Host) > 253 || (!hostName.MatchString(p.Host) && net.ParseIP(p.Host) == nil):
		return errors.New("请输入有效的主机名或 IP 地址")
	case len(p.User) > 255 || (p.User != "" && !userName.MatchString(p.User)):
		return errors.New("用户名格式无效")
	case p.Port < 1 || p.Port > 65535:
		return errors.New("端口必须介于 1 和 65535 之间")
	case !color.MatchString(p.Color):
		return errors.New("颜色格式应为 #RRGGBB")
	case p.Protocol != "" && p.Protocol != ProtocolSSH:
		return errors.New("目前仅支持 SSH 协议")
	}
	return nil
}

func (p Profile) Validate() error {
	if err := p.validateConnection(); err != nil {
		return err
	}
	if p.AuthMethod() != AuthConfigPassword && p.EncryptedPassword != nil {
		return errors.New("当前认证方式不应包含配置文件加密密码")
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
	case AuthConfigPassword:
		if err := p.validateConfigPasswordProfile(); err != nil {
			return err
		}
		return p.EncryptedPassword.validate()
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
	switch p.AuthMethod() {
	case AuthPassword:
		return nil, errors.New("钥匙串密码不能通过 OpenSSH 命令传递")
	case AuthConfigPassword:
		return nil, errors.New("配置文件中的密码不能通过 OpenSSH 命令传递")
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
	if !validAppearance(s.Appearance) {
		return errors.New("不支持的外观模式")
	}
	if _, ok := FindAccent(s.Accent); !ok {
		return errors.New("不支持的强调色")
	}
	if !validText(s.Font) || s.Size < 8 || s.Size > 72 {
		return errors.New("请输入字体名称，字号范围为 8–72 pt")
	}
	switch s.CursorStyle {
	case CursorBlock, CursorBar, CursorUnderline:
	default:
		return errors.New("不支持的光标形状")
	}
	if err := s.Screenshots.Validate(); err != nil {
		return err
	}
	if err := s.ScreenshotOutput.Validate(); err != nil {
		return err
	}
	return validateProfiles(s.Profiles)
}
