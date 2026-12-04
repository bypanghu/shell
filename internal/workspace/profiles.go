package workspace

import (
	"context"
	"fmt"
	"os"
	"slices"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type hostState struct {
	editor      *hostEditor
	attempt     *hostAttempt
	untrusted   *config.Profile
	fileBusy    bool
	generation  uint64
	returnFocus string
}

func (w *workspace) leaveProfiles() {
	s := &w.profilesUI
	w.cancelHostAttempt()
	if s.editor != nil {
		s.editor.forget()
	}
	*s = hostState{generation: s.generation + 1}
}

func (w *workspace) profilesPage(c *ui.Context) {
	s := &w.profilesUI
	ui.Row(c).Padding(20, 24, 16).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "SSH 主机").FontSize(c.Theme().Rem(1.5)).FontWeight(600).Role(ui.RoleHeading)
		ui.Spacer(c)
		ui.Button(c, "导入").Disabled(s.fileBusy).OnClick(w.importProfiles)
		ui.Button(c, "导出").Disabled(s.fileBusy).OnClick(w.exportProfiles)
		w.addHostButton(c, "新建主机", "new")
	})
	ui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).Padding(0, 24, 24).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Radius(panelCornerRadius).Background(panelSurface(c)).Border(1, c.Theme().Border).Children(func() {
				ui.Row(c).Padding(12, 16).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "已保存的主机").FontWeight(600)
					ui.Spacer(c)
					ui.Textf(c, "%d 台", len(w.settings.Profiles)).TextColor(c.Theme().TextMuted)
				})
				if len(w.settings.Profiles) == 0 {
					w.hostListEmpty(c)
				}
				for i, p := range w.settings.Profiles {
					w.profileRow(c.Key(i), i, p)
				}
			})
		})
	})
}

var profileFileFilters = []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}

// hostNative keeps blocking native sheets and file IO out of the UI frame. A
// completion cannot mutate a page that was left while a sheet was up.
func (w *workspace) hostNative(work func() func()) {
	s := &w.profilesUI
	if s.fileBusy {
		return
	}
	s.fileBusy = true
	generation := s.generation
	w.refresh()
	go func() {
		apply := work()
		mygo.RunOnMain(func() {
			if w.closed || s.generation != generation {
				return
			}
			s.fileBusy = false
			if apply != nil {
				apply()
			}
			w.refresh()
		})
	}()
}

func (w *workspace) importProfiles() {
	win := w.win
	w.hostNative(func() func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: win, Title: "导入 SSH 连接", Filters: profileFileFilters})
		if err != nil {
			return func() { w.notify("无法打开文件选择器：" + err.Error()) }
		}
		if len(paths) == 0 {
			return nil
		}
		file, err := os.Open(paths[0])
		if err != nil {
			return func() { w.notify("无法读取导入文件：" + err.Error()) }
		}
		defer file.Close()
		profiles, err := config.Import(file)
		if err != nil {
			return func() { w.notify("导入失败，请检查 JSON 文件格式：" + err.Error()) }
		}
		return func() {
			next := w.settings
			next.Profiles = append(slices.Clone(next.Profiles), profiles...)
			if err := w.saveSettings(next); err != nil {
				w.notify("无法保存导入的连接：" + err.Error())
				return
			}
			w.notify(fmt.Sprintf("已导入 %d 个连接；请在本机重新配置认证。", len(profiles)))
		}
	})
}

func (w *workspace) exportProfiles() {
	data, err := config.Export(w.settings.Profiles)
	if err != nil {
		w.notify("无法导出连接：" + err.Error())
		return
	}
	win := w.win
	w.hostNative(func() func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: win, Title: "导出 SSH 连接", DefaultPath: "ssh-profiles.json", Filters: profileFileFilters, CreateDirectories: true})
		if err == nil && path == "" {
			return nil
		}
		if err == nil {
			err = os.WriteFile(path, data, 0600)
		}
		return func() {
			if err != nil {
				w.notify("导出失败，请检查保存位置的权限：" + err.Error())
				return
			}
			w.notify("已导出 SSH 连接；备份不包含本地凭据或私钥路径。")
		}
	})
}

// hostAsync runs cancellable work and applies its result on the UI thread.
func hostAsync(ctx context.Context, work func() func()) {
	go func() {
		apply := work()
		if apply == nil || ctx.Err() != nil {
			return
		}
		mygo.RunOnMain(func() {
			if ctx.Err() == nil {
				apply()
			}
		})
	}()
}
