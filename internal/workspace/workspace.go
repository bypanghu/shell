// Package workspace owns the sessions independently of the views displaying them.
package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/base/terminal"
	"github.com/nsgo-dev/nsgo/core"
)

type session struct {
	id     int
	name   string
	term   *terminal.Terminal
	status *core.Signal[string]
}
type workspace struct {
	cx       *core.Scope
	path     string
	settings config.Settings
	loadErr  error
	sessions *core.Signal[[]*session]
	nextID   int
	active   *session
	page     string
	revision *core.Signal[int]
	notice   *core.Signal[string]
	radius   *core.Signal[core.Points]
}

func Root(cx *core.Scope) core.Node {
	dir, err := os.UserConfigDir()
	w := &workspace{cx: cx, path: filepath.Join(dir, "dev.cyros.shell", "settings.json"), settings: config.Defaults(), loadErr: err, revision: core.NewSignal(cx, 0), notice: core.NewSignal(cx, "")}
	if err == nil {
		w.settings, w.loadErr = config.Load(w.path)
	}
	w.radius = core.NewSignal(cx, core.Points(w.settings.CornerRadius))
	w.sessions = core.NewSignalFunc(cx, []*session(nil), slices.Equal[[]*session])
	w.bindAccent(cx)
	cx.SetAppearance(appearance(w.settings.Appearance))
	cx.OnKey("mod+,", w.openSettings)
	w.openLocal()
	if w.loadErr != nil {
		w.notice.Set("无法读取配置，已暂停保存：" + w.loadErr.Error())
	}
	cx.Cleanup(func() {
		for _, s := range w.sessions.GetUntracked() {
			s.term.Close()
		}
	})
	return core.View{Style: core.Style{FlexGrow: 1, Direction: core.Row, Padding: core.All(12), Gap: 8, PaddingEnv: core.EnvAll(core.EnvSafeArea)}, StyleFunc: paint(cx, groundStyle), TestID: "workspace", Children: []core.Node{
		w.sidebar(),
		core.View{Style: core.Style{FlexGrow: 1, FlexShrink: 1, MinWidth: core.Pt(0), Gap: 6, Overflow: core.Hidden}, StyleFunc: roundedPaint(cx, func(p palette) core.Style {
			if w.page == "" && w.active != nil {
				return core.Style{Background: p.ground}
			}
			return core.Style{Background: p.surface, BorderWidth: 1, BorderColor: p.border}
		}), Children: []core.Node{
			core.Show{When: func() bool { w.revision.Get(); return w.page == "" }, Then: w.sessionStrip},
			core.Dynamic(func(*core.Scope) core.Node {
				w.revision.Get()
				switch w.page {
				case "profiles":
					return core.Func(w.profiles)
				case "settings":
					return core.Func(w.settingsView)
				default:
					return w.console()
				}
			}),
			core.Show{When: func() bool { return w.notice.Get() != "" }, Then: func(*core.Scope) core.Node {
				return core.Text{ContentFunc: w.notice.Get, Style: core.Style{FontSize: 13, Padding: core.Symmetric(10, 14)}, StyleFunc: roundedPaint(cx, func(p palette) core.Style {
					return core.Style{Color: p.ink, Background: p.control}
				})}
			}},
		}}}}
}
func (w *workspace) refresh()         { w.revision.Update(func(n int) int { return n + 1 }) }
func (w *workspace) show(page string) { w.page = page; w.notice.Set(""); w.refresh() }
func (w *workspace) persist(s config.Settings) bool {
	if err := w.saveSettings(s); err != nil {
		w.notice.Set(err.Error())
		return false
	}
	return true
}
func (w *workspace) saveSettings(s config.Settings) error {
	if w.loadErr != nil {
		return fmt.Errorf("请先修复配置并重启：%s", w.path)
	}
	if err := config.Save(w.path, s); err != nil {
		return err
	}
	w.settings = s
	return nil
}
func (w *workspace) openLocal() { w.open("本地 Shell", terminal.Options{}) }

func (w *workspace) open(name string, opts terminal.Options) {
	s := &session{name: name, status: core.NewSignal(w.cx, "")}
	opts = configureTerminalCursor(opts, w.settings)
	opts.OnExit = func(code int) { w.cx.Post(func() { s.status.Set(fmt.Sprintf("已退出 · %d", code)) }) }
	t, err := terminal.New(opts)
	if err != nil {
		if opts.Conn != nil {
			opts.Conn.Close()
		}
		w.notice.Set(err.Error())
		return
	}
	w.nextID++
	s.id, s.term = w.nextID, t
	w.cx.Batch(func() {
		w.sessions.Set(append(slices.Clone(w.sessions.GetUntracked()), s))
		w.selectSession(s)
	})
}

func (w *workspace) selectSession(s *session) {
	if w.active != s || w.page != "" {
		w.active = s
		w.show("")
	}
}

func (w *workspace) closeSession(s *session) {
	sessions := w.sessions.GetUntracked()
	i := slices.Index(sessions, s)
	if i < 0 {
		return
	}
	sessions = slices.Delete(slices.Clone(sessions), i, i+1)
	w.cx.Batch(func() {
		w.sessions.Set(sessions)
		if w.active == s {
			w.active = nil
			if len(sessions) > 0 {
				w.active = sessions[min(i, len(sessions)-1)]
			}
			if w.page == "" {
				w.show("")
			}
		}
	})
	w.cx.Post(func() { s.term.Close() })
}

func (w *workspace) console() core.Node {
	if w.active == nil {
		return panel("终端", text("没有打开的会话", 14), core.View{Style: core.Style{AlignItems: core.AlignStart}, Children: []core.Node{
			w.primaryButton("打开本地 Shell", w.openLocal),
		}})
	}
	return w.terminalNode(w.active)
}
