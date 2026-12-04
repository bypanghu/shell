package workspace

import "cyros.com/shell/internal/config"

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

func (s *session) savedProfile(profiles []config.Profile) (int, config.Profile, bool) {
	for i, p := range profiles {
		if p.Label == s.name && sshSource(p, s.source.verify) == s.source {
			return i, p, true
		}
	}
	return -1, config.Profile{}, false
}

func (w *workspace) duplicateSession(s *session) {
	if s.address() == "" {
		w.openLocalShell(s.source.shell)
		return
	}
	// Resolve the current profile, not an old credential or the new endpoint
	// of a profile whose label happens to match.
	i, p, ok := s.savedProfile(w.settings.Profiles)
	if !ok {
		w.notify("原 SSH 配置已删除或更改，请从主机列表重新连接。")
		return
	}
	w.startSavedProfile(i, p, s.source.verify)
}
