package workspace

import (
	"context"
	"errors"
	"time"

	"cyros.com/shell/internal/hostmonitor"
)

const monitorInterval = 5 * time.Second

type monitorRunner func(context.Context, string) ([]byte, error)

type sessionMonitor struct {
	run         monitorRunner
	unsupported bool
	details     *dialogZoom
	reading     monitorReading
}

type activeHostMonitor struct {
	owner  *session
	cancel context.CancelFunc
	paused bool
}

func (w *workspace) setMonitorPaused(paused bool) {
	w.monitor.paused = paused
	w.syncHostMonitor()
	w.refresh()
}

func (w *workspace) syncHostMonitor() {
	s := w.active
	if w.closed || w.win == nil || w.page != "" || w.monitor.paused || s == nil || s.exited() || s.monitor.run == nil || s.monitor.unsupported {
		s = nil
	}
	if s == nil {
		w.monitor.selectHost(nil, nil)
		return
	}
	w.monitor.selectHost(s, w.win.Update)
}

// The poller owns no UI state. Even A → B → A cannot publish a sample from
// the first visit: each selection gets a fresh context and CPU baseline.
func (m *activeHostMonitor) selectHost(s *session, post func(func())) {
	if m.owner == s {
		return
	}
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
		m.owner.monitor.details = nil
		m.owner.monitor.reading = monitorReading{}
	}
	m.owner = s
	if s == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	run := s.monitor.run
	go pollHost(ctx, run, func(r monitorReading) {
		post(func() {
			if ctx.Err() != nil {
				return
			}
			if errors.Is(r.err, hostmonitor.ErrNotLinux) {
				s.monitor.unsupported = true
				m.selectHost(nil, post)
				return
			}
			s.monitor.reading = r
		})
	})
}
