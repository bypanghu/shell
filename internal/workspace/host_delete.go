package workspace

import (
	"errors"
	"fmt"
	"slices"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type hostEditResult int

const (
	hostCanceled hostEditResult = iota
	hostSaved
	hostDeleted
)

func (w *workspace) deleteHostButton(cx *core.Scope, original config.Profile, report func(string), done func(hostEditResult)) core.Node {
	return ui.Button{Text: "删除主机", Variant: ui.ButtonDanger, TestID: "delete-host", OnPress: func() {
		base.ShowAlertDialog(cx, base.AlertDialog{
			Title:         fmt.Sprintf("删除主机「%s」？", original.Label),
			Description:   "将移除此连接及其保存的密码。不会断开已打开的会话，也不会修改远端服务器。",
			Actions:       []core.AlertAction{{Label: "取消", Role: core.AlertCancel}, {Label: "删除", Role: core.AlertDestructive}},
			CloseOnEscape: core.ToggleOn,
		}, func(choice string) {
			if choice != "删除" {
				return
			}
			s := w.settings
			i := slices.Index(s.Profiles, original)
			if i < 0 {
				report("主机配置已更改，请重新打开编辑窗口。")
				return
			}
			s.Profiles = slices.Delete(slices.Clone(s.Profiles), i, i+1)
			if err := w.saveSettings(s); err != nil {
				report(err.Error())
				return
			}
			var cleanupFailed bool
			if original.CredentialID != "" && !slices.ContainsFunc(s.Profiles, func(p config.Profile) bool {
				return p.CredentialID == original.CredentialID && p.SameEndpoint(original)
			}) {
				if err := auth.DeletePassword(original); err != nil && !errors.Is(err, auth.ErrMissing) {
					cleanupFailed = true
				}
			}
			if cleanupFailed {
				w.messages.warning("host-delete-message", "连接已删除，但未能清理钥匙串密码，请在钥匙串访问中手动清理。")
			} else {
				w.messages.success("host-delete-message", "已删除连接")
			}
			done(hostDeleted)
		})
	}}
}
