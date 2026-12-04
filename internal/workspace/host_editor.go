package workspace

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo/ui"
)

// Values live for the lifetime of the modal, rather than for one MyGo frame.
type hostEditor struct {
	index                                               int
	original                                            config.Profile
	opener, title                                       string
	zoom                                                dialogZoom
	label, host, user, port, method, identity, password string
	color                                               ui.Color
	focus, tested                                       bool
	message                                             string
	diagnostic                                          *hostTestDialog
}

func (w *workspace) beginHostEditor(i int, opener string, zoom dialogZoom) {
	s := &w.profilesUI
	if s.editor != nil || s.fileBusy || i >= len(w.settings.Profiles) {
		return
	}
	w.cancelHostAttempt()
	p := config.Profile{Port: 22, Color: "#69B6AD"}
	title := "新建 SSH 连接"
	if i >= 0 {
		p = w.settings.Profiles[i]
		title = "编辑 SSH 连接"
	}
	s.editor = &hostEditor{index: i, original: p, opener: opener, title: title, zoom: zoom,
		label: p.Label, host: p.Host, user: p.User, port: strconv.Itoa(p.Port),
		method: p.AuthMethod(), identity: p.IdentityPath, color: hostColor(p.Color), focus: true}
	w.refresh()
}

func (d *hostEditor) invalidateTest() { d.closeTest(); d.tested = false; d.message = "" }
func (d *hostEditor) forget()         { d.invalidateTest(); d.password = "" }

func (w *workspace) closeHostEditor(d *hostEditor, deleted bool) {
	if w.profilesUI.editor != d {
		return
	}
	d.forget()
	w.profilesUI.editor = nil
	w.profilesUI.returnFocus = d.opener
	if deleted || (d.opener == "empty" && len(w.settings.Profiles) != 0) {
		w.profilesUI.returnFocus = "new"
	}
	w.refresh()
}

func (w *workspace) hostOverlay(c *ui.Context) {
	if d := w.profilesUI.editor; d != nil {
		w.hostEditorForm(c.Key("host editor"), d)
		if test := d.diagnostic; test != nil {
			w.hostTestView(c.Key("host test"), d, test)
		}
	}
}

func (d *hostEditor) buildProfile(requireLabel bool) (config.Profile, error) {
	port, err := strconv.Atoi(strings.TrimSpace(d.port))
	if err != nil {
		return config.Profile{}, errors.New("端口必须是整数")
	}
	p := config.Profile{Label: strings.TrimSpace(d.label), Host: strings.TrimSpace(d.host), User: strings.TrimSpace(d.user),
		Port: port, Color: fmt.Sprintf("#%02X%02X%02X", d.color.R, d.color.G, d.color.B), Protocol: config.ProtocolSSH, Auth: d.method}
	if !requireLabel && p.Label == "" {
		p.Label = "test"
	}
	if p.Auth == config.AuthKey {
		p.IdentityPath = d.identity
	}
	return p, nil
}

func (w *workspace) saveHostEditor(d *hostEditor) {
	if w.profilesUI.editor != d || d.diagnostic != nil || w.profilesUI.fileBusy {
		return
	}
	if !d.tested {
		d.message = "请先测试连接"
		return
	}
	if w.loadErr != nil {
		d.message = "请先修复配置并重启：" + w.loadErr.Error()
		return
	}
	if !w.hostEditorCurrent(d) {
		d.message = "主机配置已更改，请重新打开编辑窗口。"
		return
	}
	p, err := d.buildProfile(true)
	if err != nil {
		d.message = err.Error()
		return
	}
	var store bool
	switch p.Auth {
	case config.AuthPassword:
		if !auth.Available {
			d.message = auth.ErrUnavailable.Error()
			return
		}
		if d.password != "" {
			store = true
			p.CredentialID = auth.NewCredentialID()
		} else if d.original.AuthMethod() == config.AuthPassword && p.SameEndpoint(d.original) && d.original.CredentialID != "" {
			p.CredentialID = d.original.CredentialID
		} else {
			d.message = hostPasswordNeeded
			return
		}
	case config.AuthConfigPassword:
		p.EncryptedPassword, err = sealEncryptedPassword(p, d.original, d.password, w.unlockKey)
		if err != nil {
			d.message = err.Error()
			return
		}
	}
	next := w.settings
	next.Profiles = slices.Clone(next.Profiles)
	if d.index < 0 {
		next.Profiles = append(next.Profiles, p)
	} else {
		next.Profiles[d.index] = p
	}
	if err := next.Validate(); err != nil {
		d.message = err.Error()
		return
	}
	if store {
		password := []byte(d.password)
		err := auth.StorePassword(p, password)
		clear(password)
		if err != nil {
			d.message = err.Error()
			return
		}
	}
	if err := w.saveSettings(next); err != nil {
		d.message = err.Error()
		if store && auth.DeletePassword(p) != nil {
			d.message += "\n" + hostCredentialCleanup
		}
		return
	}
	if w.profilesUI.untrusted != nil && *w.profilesUI.untrusted == d.original {
		w.profilesUI.untrusted = nil
	}
	message := "已保存连接。"
	if cleanupHostPassword(d.original, next.Profiles) {
		message += hostCredentialCleanup
	}
	w.closeHostEditor(d, false)
	w.notify(message)
}

func (w *workspace) hostEditorCurrent(d *hostEditor) bool {
	return d.index < 0 || d.index < len(w.settings.Profiles) && w.settings.Profiles[d.index] == d.original
}
