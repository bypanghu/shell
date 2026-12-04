package workspace

import (
	"errors"
	"fmt"
	"slices"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
)

const hostCredentialCleanup = "未能删除不再使用的钥匙串记录，请在钥匙串访问中手动清理。"

func (w *workspace) confirmHostDelete(d *hostEditor) {
	win, label := w.win, d.original.Label
	w.hostNative(func() func() {
		result, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: win, Type: mygo.MessageWarning,
			Title:   fmt.Sprintf("删除主机「%s」？", label),
			Message: "将移除此连接及其保存的密码。不会断开已打开的会话，也不会修改远端服务器。",
			Buttons: []string{"删除", "取消"}, DefaultButton: 1, CancelButton: 1})
		return func() {
			if w.profilesUI.editor != d {
				return
			}
			if err != nil {
				d.message = "无法打开删除确认：" + err.Error()
				return
			}
			if result.Button == 0 {
				w.deleteHost(d)
			}
		}
	})
}

func (w *workspace) deleteHost(d *hostEditor) {
	if d.index < 0 || !w.hostEditorCurrent(d) {
		d.message = "主机配置已更改，请重新打开编辑窗口。"
		return
	}
	next := w.settings
	next.Profiles = slices.Delete(slices.Clone(next.Profiles), d.index, d.index+1)
	if err := w.saveSettings(next); err != nil {
		d.message = err.Error()
		return
	}
	if w.profilesUI.untrusted != nil && *w.profilesUI.untrusted == d.original {
		w.profilesUI.untrusted = nil
	}
	message := "已删除连接。"
	if cleanupHostPassword(d.original, next.Profiles) {
		message += hostCredentialCleanup
	}
	w.closeHostEditor(d, true)
	w.notify(message)
}

func cleanupHostPassword(p config.Profile, remaining []config.Profile) (failed bool) {
	if p.CredentialID == "" || slices.ContainsFunc(remaining, func(other config.Profile) bool {
		return other.CredentialID == p.CredentialID && other.SameEndpoint(p)
	}) {
		return false
	}
	err := auth.DeletePassword(p)
	return err != nil && !errors.Is(err, auth.ErrMissing)
}
