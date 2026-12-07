package workspace

import (
	"fmt"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func (p *settingsState) readLoginPreference() {
	if runtime.GOOS != "darwin" {
		return
	}
	p.loginUnavailable = !mygo.App.IsPackaged()
	if p.loginUnavailable {
		return
	}
	p.saved.openAtLogin = mygo.App.OpenAtLogin()
	p.draft.openAtLogin = p.saved.openAtLogin
}

func (p *settingsState) applyLoginPreference() error {
	if p.draft.openAtLogin == p.saved.openAtLogin || p.loginUnavailable {
		return nil
	}
	if err := mygo.App.SetOpenAtLogin(p.draft.openAtLogin); err != nil {
		return fmt.Errorf("未能更改自动启动，请检查「系统设置 → 通用 → 登录项」：%w", err)
	}
	return nil
}

func (w *workspace) systemPreferences(c *ui.Context) {
	if runtime.GOOS != "darwin" {
		return
	}
	p := &w.prefs
	prefGroup(c, "启动与菜单栏", func() {
		preferenceSwitch(c, "登录时自动启动", &p.draft.openAtLogin).Disabled(p.loginUnavailable)
		if p.loginUnavailable {
			preferenceHint(c, "请从打包的 .app 打开 Cyros Shell，再设置登录时自动启动。")
		}
		preferenceSwitch(c, "在菜单栏显示图标", &p.draft.showMenuBarIcon)
		preferenceHint(c, "点击菜单栏图标可将主窗口带回前台。")
	})
}
