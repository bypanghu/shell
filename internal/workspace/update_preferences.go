package workspace

import (
	"context"

	"cyros.com/shell/internal/update"
	"github.com/nsgo-dev/nsgo/core"
)

func updatePreferences(cx *core.Scope) core.Node {
	return updatePanel(cx, core.App().Version, update.Check)
}

func updatePanel(cx *core.Scope, version string, lookup func(context.Context, string) (update.Result, error)) core.Node {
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
	return prefGroup(cx, sectionHeading(cx, "软件更新"), hint(label), core.Dynamic(func(sc *core.Scope) core.Node {
		check := button("检查更新", func() { attempt.Update(func(n int) int { return n + 1 }) })
		switch result.State() {
		case core.ResourceUnresolved:
			return check
		case core.ResourcePending, core.ResourceRefreshing:
			return hint("正在检查 GitHub Releases…")
		case core.ResourceErrored:
			return core.View{Children: []core.Node{hint("检查失败：" + result.Err().Error()), check}}
		}
		r, _ := result.Get()
		message := "当前已是最新版本。"
		switch {
		case r.Tag == "":
			message = "暂无公开的正式版本。"
		case r.Newer || version == "":
			message = "最新发布：" + r.Tag
			return core.View{Children: []core.Node{hint(message), button("打开发布页", func() { sc.OpenURL(update.ReleasePage+r.Tag, nil) }), check}}
		}
		return core.View{Children: []core.Node{hint(message), check}}
	}))
}
