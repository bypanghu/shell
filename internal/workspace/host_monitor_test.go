package workspace

import (
	"context"
	"errors"
	"testing"
	"time"

	"cyros.com/shell/internal/hostmonitor"
	"github.com/egoist/mygo/ui"
)

func TestHostMonitorDetails(t *testing.T) {
	prefs := defaultTerminalSettings()
	s, _ := testTerminal(t, terminalPreferencesOf(prefs))
	s.name, s.source.host = "开发服务器", "server.test"
	s.monitor.run = func(context.Context, string) ([]byte, error) { return nil, errors.New("offline") }
	s.monitor.reading = monitorReading{at: time.Now(), sample: hostmonitor.Sample{
		Host: hostmonitor.HostInfo{Name: "server.test", OS: "Linux"},
		CPU:  hostmonitor.CPU{Percent: 17, Logical: 4}, Memory: hostmonitor.Memory{Used: 4 << 30, Total: 8 << 30, Percent: 50},
		Disks: []hostmonitor.Disk{{Mount: "/", Used: 16 << 30, Total: 64 << 30, Percent: 25}},
	}}
	w := workspace{active: s, sessions: []*session{s}, settings: prefs}
	app := ui.NewTester(w.layout, 720, 440)
	if err := app.Click("服务器详情"); err != nil {
		t.Fatal(err)
	}
	app.Advance(time.Second)
	for _, text := range []string{"4.0 GiB / 8.0 GiB（50%）", "/ · 16.0 GiB / 64.0 GiB（25%）", "未检测到可读的显卡"} {
		if !app.HasText(text) {
			t.Fatalf("missing %q in %v", text, app.Texts())
		}
	}
	app.Key(0, ui.KeyEscape)
	if s.monitor.details != nil {
		t.Fatal("details remained open after Escape")
	}
	s.monitor.unsupported = true
	app.Frame()
	if app.HasText("服务器详情") {
		t.Fatal("non-Linux host has a monitor bar")
	}
}

func TestHostMonitorSkipsNonLinux(t *testing.T) {
	s := &session{monitor: sessionMonitor{run: func(context.Context, string) ([]byte, error) {
		return []byte("HOSTMON-ERR not-linux Darwin\n"), nil
	}}}
	var m activeHostMonitor
	posted := make(chan func(), 1)
	defer m.selectHost(nil, nil)
	m.selectHost(s, func(apply func()) { posted <- apply })
	select {
	case apply := <-posted:
		apply()
	case <-time.After(time.Second):
		t.Fatal("no OS detection result")
	}
	if !s.monitor.unsupported || m.owner != nil || m.cancel != nil {
		t.Fatal("non-Linux host kept its sampler")
	}
}

// Simulate changing tabs and returning to the original one before a queued
// result is delivered. Both the in-flight channel and the old UI update must stop.
func TestHostMonitorFollowsSelection(t *testing.T) {
	started := make(chan context.Context, 3)
	posted := make(chan func(), 3)
	post := func(fn func()) { posted <- fn }
	a := &session{monitor: sessionMonitor{run: func(ctx context.Context, _ string) ([]byte, error) {
		started <- ctx
		return nil, errors.New("sample A")
	}}}
	b := &session{monitor: sessionMonitor{run: func(ctx context.Context, _ string) ([]byte, error) {
		started <- ctx
		<-ctx.Done()
		return nil, ctx.Err()
	}}}
	var m activeHostMonitor
	defer m.selectHost(nil, post)
	m.selectHost(a, post)
	m.selectHost(a, post) // a redraw/duplicate selection does not start another poller.
	nextStart := func() context.Context {
		t.Helper()
		select {
		case ctx := <-started:
			return ctx
		case <-time.After(time.Second):
			t.Fatal("no sample started")
			return nil
		}
	}
	_ = nextStart()
	var stale func()
	select {
	case stale = <-posted:
	case <-time.After(time.Second):
		t.Fatal("no update queued")
	}
	m.selectHost(b, post)
	ctxB := nextStart()
	m.selectHost(a, post)
	select {
	case <-ctxB.Done():
	case <-time.After(time.Second):
		t.Fatal("inactive host not canceled")
	}
	stale()
	if a.monitor.reading.err != nil {
		t.Fatal("previous selection's result reached the new selection")
	}
	_ = nextStart()
	select {
	case fn := <-posted:
		fn()
	case <-time.After(time.Second):
		t.Fatal("no update for reselected host")
	}
	if a.monitor.reading.err == nil {
		t.Fatal("failed sample was not reported")
	}
	m.selectHost(nil, post)
	if m.owner != nil || m.cancel != nil || a.monitor.reading.err != nil {
		t.Fatal("monitor state survived deselection")
	}
}
