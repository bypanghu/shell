package workspace

import (
	"context"

	"cyros.com/shell/internal/update"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

func updatePreferences(cx *core.Scope, messages *messageCenter) core.Node {
	return updatePanel(cx, messages, core.App().Version, update.Check)
}

func updatePanel(cx *core.Scope, messages *messageCenter, version string, lookup func(context.Context, string) (update.Result, error)) core.Node {
	label := "当前版本：" + version
	if version == "" {
		label = "当前版本：开发构建"
	}
	attempt := core.NewSignal(cx, 0)
	result := core.NewResource(cx, func() (int, bool) {
		n := attempt.Get()
		return n, n > 0
	}, func(ctx context.Context, _ int, _ core.ResourceInfo) (update.Result, error) {
		return lookup(ctx, version)
	})
	const messageID = "preferences-update-message"
	cx.Effect(func() {
		switch result.State() {
		case core.ResourceErrored:
			err := result.Err()
			cx.Untrack(func() { messages.failure(messageID, "检查更新失败，请检查网络后重试。"+err.Error()) })
		case core.ResourceReady:
			r, _ := result.Get()
			cx.Untrack(func() {
				switch {
				case r.Tag == "":
					messages.warning(messageID, "暂无公开的正式版本。")
				case r.Newer || version == "":
					messages.success(messageID, "最新发布："+r.Tag)
				default:
					messages.success(messageID, "当前已是最新版本。")
				}
			})
		}
	})
	busy := func() bool {
		state := result.State()
		return state == core.ResourcePending || state == core.ResourceRefreshing
	}
	check := ui.Button{TextFunc: func() string {
		if busy() {
			return "正在检查…"
		}
		return "检查更新"
	}, Disabled: busy, Variant: ui.ButtonSecondary, OnPress: func() {
		messages.dismiss(messageID)
		attempt.Update(func(n int) int { return n + 1 })
	}}
	return prefGroup(cx, sectionHeading(cx, "软件更新"), hint(label), row(check, core.Dynamic(func(sc *core.Scope) core.Node {
		if r, ok := result.Get(); ok && r.Tag != "" && (r.Newer || version == "") {
			return button("打开发布页", func() { sc.OpenURL(update.ReleasePage+r.Tag, nil) })
		}
		return nil
	})))
}
