package workspace

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"cyros.com/shell/internal/update"
	"github.com/egoist/mygo/ui"
)

func TestUpdatePanelRetryAndOpenRelease(t *testing.T) {
	responses := make(chan error, 2)
	posted := make(chan func(), 1)
	var state updateState
	t.Cleanup(state.reset)
	app := ui.NewTester(func(c *ui.Context) {
		updatePanel(c, &state, "0.1.9", func(ctx context.Context, version string) (update.Result, error) {
			if version != "0.1.9" {
				return update.Result{}, errors.New("unexpected current version")
			}
			select {
			case err := <-responses:
				return update.Result{Tag: "v0.1.10", Newer: true}, err
			case <-ctx.Done():
				return update.Result{}, ctx.Err()
			}
		}, func(fn func()) { posted <- fn })
	}, 640, 360)
	requireText := func(label string) {
		t.Helper()
		if !app.HasText(label) {
			t.Fatalf("missing %q from %v", label, app.Texts())
		}
	}
	click := func(label string) {
		t.Helper()
		if err := app.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	respond := func(err error) {
		t.Helper()
		responses <- err
		select {
		case fn := <-posted:
			fn()
			app.Frame()
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for update check")
		}
	}

	requireText("当前版本：0.1.9")
	click("检查更新")
	requireText("正在检查…")
	respond(errors.New("offline"))
	requireText("检查更新失败，请检查网络后重试。offline")
	click("检查更新")
	respond(nil)
	requireText("最新发布：v0.1.10")
	click("打开发布页")
	if want := []string{"https://github.com/bypanghu/shell/releases/tag/v0.1.10"}; !slices.Equal(app.OpenedURLs(), want) {
		t.Fatalf("opened %v, want %v", app.OpenedURLs(), want)
	}
}

func TestUpdatePanelIgnoresCompletionAfterReset(t *testing.T) {
	var state updateState
	posted := make(chan func(), 1)
	state.check("", func(context.Context, string) (update.Result, error) {
		return update.Result{Tag: "v0.1.10"}, nil
	}, func(fn func()) { posted <- fn })
	t.Cleanup(state.reset)
	select {
	case fn := <-posted:
		state.reset()
		fn()
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for update check")
	}
	if state.request != nil || state.message != "" || state.result.Tag != "" {
		t.Fatal("completion after reset changed update state")
	}
}
