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
	reading     monitorReading
	history     []monitorPoint
}

type activeHostMonitor struct {
	owner   *session
	cancel  context.CancelFunc
	paused  bool
	details *monitorPanel
	width   float32
}

func (w *workspace) setMonitorPaused(paused bool) {
	w.monitor.paused = paused
	w.syncHostMonitor()
	w.refresh()
}

func (w *workspace) syncHostMonitor() {
	s := w.active
	if w.closed || w.win == nil || w.page != "" || s == nil || s.exited() || s.monitor.run == nil || s.monitor.unsupported {
		s = nil
	}
	if d := w.monitor.details; d != nil && d.owner != s {
		w.closeMonitorPanel()
	}
	if w.monitor.paused {
		s = nil
	}
	if s == nil {
		w.monitor.selectHost(nil, nil)
		return
	}
	w.monitor.selectHost(s, func(apply func()) {
		w.win.Update(func() {
			apply()
			if d := w.monitor.details; d != nil && d.owner.monitor.unsupported {
				w.closeMonitorPanel()
			}
		})
	})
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
		old := &m.owner.monitor
		if !old.reading.at.IsZero() {
			old.appendPoint(missingMonitorPoint(time.Now()))
		}
		old.reading = monitorReading{}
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
			s.monitor.record(r)
		})
	})
}
