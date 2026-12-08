package workspace

import (
	"fmt"
	"slices"
	"sync/atomic"

	"cyros.com/shell/internal/auth"
	"cyros.com/shell/internal/config"
	"cyros.com/shell/internal/localshell"
	"cyros.com/shell/internal/terminalread"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/terminal"
)

type session struct {
	source          sessionSource
	id              int
	name            string
	term            *terminal.Terminal
	monitor         sessionMonitor
	openFiles       hostFileOpener
	prefs           terminalPrefs
	showSSHProgress bool
	tabWasSelected  bool
	viewport        terminalViewport
	hasOutput       bool
	outputDirty     atomic.Bool
	lastDigest      uint64
	hasDigest       bool
	redrawHooked    bool
}

func (w *workspace) openLocal() {
	if !w.confirmHostFileNavigation(w.openLocal) {
		w.openLocalShell(w.settings.LocalShell)
	}
}

func (w *workspace) openLocalShell(path string) {
	opts, err := localshell.Options(path)
	if err != nil {
		w.notify(err.Error() + "。请到「设置 → 终端行为」重新选择本地 Shell。")
		return
	}
	w.openSession("Local Shell", opts, sessionSource{shell: path})
}

func (w *workspace) openProfileCommand(p config.Profile) {
	cmd, err := p.Command()
	if err != nil {
		w.notify("无法打开 SSH 会话，请检查主机设置。" + err.Error())
		return
	}
	if w.openSession(p.Label, terminal.Options{Command: cmd}, sshSource(p, false)) {
		w.notify("已启动 SSH 会话「" + p.Label + "」")
	}
}

func (w *workspace) verifyProfile(p config.Profile) {
	source := sshSource(p, true)
	p.Auth, p.CredentialID, p.EncryptedPassword = config.AuthInteractive, "", nil
	cmd, err := p.Command()
	if err != nil {
		w.notify("无法打开 SSH 会话，请检查主机设置。" + err.Error())
		return
	}
	// Verify the actual endpoint (not an alias) via OpenSSH's own prompt.
	cmd = append([]string{cmd[0], "-F", "/dev/null", "-o", "StrictHostKeyChecking=ask"}, cmd[1:]...)
	w.openSession(p.Label, terminal.Options{Command: cmd}, source)
}

// openSSHConn takes ownership of the authenticated connection on both success
// and failure. The plugin forwards grid changes to auth.Conn.Resize.
func (w *workspace) openSSHConn(p config.Profile, conn *auth.Conn) {
	if conn != nil && w.openSession(p.Label, terminal.Options{Conn: conn}, sshSource(p, false)) {
		w.notify("已连接「" + p.Label + "」")
	}
}

func (w *workspace) openSession(name string, opts terminal.Options, source sessionSource) bool {
	s := &session{name: name, source: source, prefs: terminalPreferencesOf(w.settings)}
	if source.host != "" && len(opts.Command) > 0 {
		// Keep the real OpenSSH diagnostics and prompts on its interactive PTY.
		opts.Command = append([]string{opts.Command[0], "-v"}, opts.Command[1:]...)
		s.showSSHProgress = true
	}
	cleanupChannels := s.setupSSHChannels(&opts)
	opts = s.prefs.options(opts)
	if w.win != nil {
		signalOutput := func() {
			s.outputDirty.Store(true)
			go mygo.RunOnMain(func() {
				if slices.Contains(w.sessions, s) {
					w.refresh()
				}
			})
		}
		opts.OnTitle = func(string) { signalOutput() }
		opts.OnBell = signalOutput
		opts.OnNotify = func(string, string) { signalOutput() }
		opts.OnExit = func(int) {
			// The terminal may invoke OnExit synchronously during Close before a
			// local process has started. Do not wait on UI dispatch from Close.
			go mygo.RunOnMain(func() {
				if slices.Contains(w.sessions, s) {
					w.syncHostMonitor()
					w.refresh()
				}
			})
		}
	}
	if cleanupChannels != nil {
		onExit := opts.OnExit
		opts.OnExit = func(code int) {
			cleanupChannels()
			if onExit != nil {
				onExit(code)
			}
		}
	}
	term, err := terminal.New(opts)
	if err != nil {
		if cleanupChannels != nil {
			cleanupChannels()
		}
		if opts.Conn != nil {
			_ = opts.Conn.Close()
		}
		w.notify("无法打开终端：" + err.Error())
		return false
	}
	w.nextID++
	s.id, s.term = w.nextID, term
	w.sessions = append(w.sessions, s)
	w.selectSession(s)
	return true
}

func (w *workspace) selectSession(s *session) {
	if s != nil && slices.Contains(w.sessions, s) && (w.active != s || w.page != "") {
		if w.active != nil && w.active != s {
			w.active.captureDigest()
		}
		w.active = s
		s.clearOutput()
		if w.page != "" {
			w.show("") // release the previous page's editors, requests and shortcut recorder
		} else {
			w.syncHostMonitor()
			w.refresh()
		}
	}
}

func (s *session) captureDigest() {
	s.lastDigest, s.hasDigest = terminalread.ScreenDigest(s.term)
	s.outputDirty.Store(false)
}

func (s *session) clearOutput() {
	s.hasOutput = false
	s.outputDirty.Store(false)
}

func (w *workspace) syncSessionOutputs() {
	for _, s := range w.sessions {
		if w.page == "" && w.active == s {
			s.clearOutput()
			continue
		}
		if !s.hasOutput && s.outputDirty.Swap(false) {
			digest, ok := terminalread.ScreenDigest(s.term)
			if !ok || !s.hasDigest || digest != s.lastDigest {
				s.hasOutput = true
			}
		}
	}
}

func (w *workspace) closeSessions() {
	all := w.sessions
	w.sessions, w.active = nil, nil
	for _, s := range all {
		s.close()
	}
}

func (s *session) close() {
	if s.term != nil {
		_ = s.term.Close()
	}
}

func (s *session) exited() bool {
	if s.term != nil {
		select {
		case <-s.term.Done():
			return true
		default:
		}
	}
	return false
}

func (s *session) tabLabel() string {
	if s.exited() {
		return fmt.Sprintf("%s · 已退出 · %d", s.name, s.term.ExitCode())
	}
	return s.name
}
