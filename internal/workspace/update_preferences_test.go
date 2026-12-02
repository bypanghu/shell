package workspace

import (
	"context"
	"errors"
	"testing"
	"time"

	"cyros.com/shell/internal/update"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestUpdatePanelRetryAndOpenRelease(t *testing.T) {
	responses := make(chan error, 2)
	responses <- errors.New("offline")
	responses <- nil
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		messages := newMessageCenter(cx)
		return core.View{Style: fill, Children: []core.Node{updatePanel(cx, messages, "0.1.9", func(context.Context, string) (update.Result, error) {
			return update.Result{Tag: "v0.1.10", Newer: true}, <-responses
		}), messages.node()}}
	})
	app.Find("text:当前版本：0.1.9")
	app.Press("role:button 检查更新")
	app.WaitFor("text:检查更新失败，请检查网络后重试。offline", time.Second)
	app.Press("role:button 检查更新")
	app.WaitFor("text:最新发布：v0.1.10", time.Second)
	app.Press("role:button 打开发布页")
	if len(app.OpenedURLs) != 1 || app.OpenedURLs[0] != "https://github.com/bypanghu/shell/releases/tag/v0.1.10" {
		t.Fatalf("opened %v", app.OpenedURLs)
	}
}
