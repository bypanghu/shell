package workspace

import (
	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
)

// A tab remembers how it was opened, not its live connection or credentials.
type sessionSource struct {
	shell            string
	host, user, auth string
	port             int
	verify           bool
}

func sshSource(p config.Profile, verify bool) sessionSource {
	return sessionSource{host: p.Host, user: p.User, port: p.Port, auth: p.AuthMethod(), verify: verify}
}

func (s *session) address() string { return s.source.host }

func (w *workspace) duplicateSession(s *session) {
	if s.address() == "" {
		w.openLocalShell(s.source.shell)
		return
	}
	// Resolve the current profile rather than reusing an old password or
	// reconnecting to a different endpoint that now has this label.
	lookup := func() (int, config.Profile, bool) {
		for i, p := range w.settings.Profiles {
			if p.Label == s.name && sshSource(p, s.source.verify) == s.source {
				return i, p, true
			}
		}
		w.messages.warning("session-profile", "原 SSH 配置已删除或更改，请从主机列表重新连接。")
		return -1, config.Profile{}, false
	}
	i, p, ok := lookup()
	if !ok {
		return
	}
	state := newProfileConnect(w.cx)
	w.withHostPermission(w.cx, state, i, p.Host, func() {
		i, p, ok := lookup()
		if !ok {
			return
		}
		if s.source.verify {
			w.verifyProfile(p)
			return
		}
		w.connectProfile(w.cx, state, i, p)
	})
}

func newProfileConnect(cx *core.Scope) *profileConnect {
	return &profileConnect{pending: core.NewSignal(cx, -1), unknown: core.NewSignal(cx, -1), unlocking: core.NewSignal(cx, false)}
}
