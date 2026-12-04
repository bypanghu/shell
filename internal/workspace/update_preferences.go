package workspace

import (
	"context"

	"cyros.com/shell/internal/update"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type updateState struct {
	// Only accessed on the UI thread. An attempt owns its context, so a
	// completion queued before leaving the page cannot change a newer panel.
	request context.Context
	cancel  context.CancelFunc
	result  update.Result
	message string
	failed  bool
}

type updateLookup func(context.Context, string) (update.Result, error)

func (s *updateState) reset() {
	if s.cancel != nil {
		s.cancel()
	}
	*s = updateState{}
}

func (s *updateState) check(version string, lookup updateLookup, post func(func())) {
	if s.request != nil {
		return
	}
	s.reset()
	ctx, cancel := context.WithCancel(context.Background())
	s.request, s.cancel = ctx, cancel
	go func() {
		result, err := lookup(ctx, version)
		if ctx.Err() != nil {
			return
		}
		post(func() {
			if s.request != ctx {
				return
			}
			s.reset()
			s.result = result
			s.failed = err != nil
			switch {
			case err != nil:
				s.message = "检查更新失败，请检查网络后重试。" + err.Error()
			case result.Tag == "":
				s.message = "暂无公开的正式版本。"
			case result.Newer || version == "":
				s.message = "最新发布：" + result.Tag
			default:
				s.message = "当前已是最新版本。"
			}
		})
	}()
}

func (w *workspace) updatePreferences(c *ui.Context) {
	updatePanel(c, &w.prefs.update, mygo.App.Version(), update.Check, w.win.Update)
}

func updatePanel(c *ui.Context, s *updateState, version string, lookup updateLookup, post func(func())) {
	prefGroup(c, "软件更新", func() {
		current := version
		if current == "" {
			current = "开发构建"
		}
		preferenceHint(c, "当前版本："+current)
		ui.Row(c).AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
			label := "检查更新"
			busy := s.request != nil
			if busy {
				label = "正在检查…"
			}
			if ui.Button(c.Key("check-updates"), label).Disabled(busy).Clicked() {
				s.check(version, lookup, post)
				c.Invalidate()
			}
			if r := s.result; !s.failed && r.Tag != "" && (r.Newer || version == "") {
				if ui.Button(c.Key("open-release"), "打开发布页").Clicked() {
					c.OpenURL(update.ReleasePage + r.Tag)
				}
			}
		})
		if s.message != "" {
			if s.failed {
				ui.Text(c, s.message).TextColor(c.Theme().Danger)
			} else {
				preferenceHint(c, s.message)
			}
		}
	})
}
