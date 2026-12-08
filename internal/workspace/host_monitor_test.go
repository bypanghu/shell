package workspace

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"cyros.com/shell/internal/hostmonitor"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestHostMonitorDetails(t *testing.T) {
	prefs := defaultTerminalSettings()
	s, _ := testTerminal(t, terminalPreferencesOf(prefs))
	s.name, s.source.host = "开发服务器", "server.test"
	s.monitor.run = func(context.Context, string) ([]byte, error) { return nil, errors.New("offline") }
	s.monitor.record(monitorReading{at: time.Now(), sample: hostmonitor.Sample{
		Uptime:   53 * 24 * time.Hour,
		Networks: []hostmonitor.Network{{Name: "eth0", RX: 12288, TX: 18432}},
		Host:     hostmonitor.HostInfo{Name: "server.test", OS: "Linux"},
		CPU:      hostmonitor.CPU{Percent: 17, Logical: 4},
		Memory:   hostmonitor.Memory{Used: 4 << 30, Total: 8 << 30, Percent: 50},
		Disks:    []hostmonitor.Disk{{Mount: "/", Used: 16 << 30, Total: 64 << 30, Percent: 25}},
	}})
	w := workspace{active: s, sessions: []*session{s}, settings: prefs}
	app := ui.NewTester(w.layout, 720+monitorRailWidth+monitorDivider, 440)
	if !app.HasText("服务器详情") || !app.HasText("17%") || !app.HasText("↓12KB/s") || app.HasText("运行时间") || app.HasText("CPU使用率趋势") {
		t.Fatal("terminal should show the compact rail only")
	}
	before := s.viewport.size
	if err := app.Click("服务器详情"); err != nil {
		t.Fatal(err)
	}
	app.SetSize(720+monitorDefaultWidth+monitorDivider, 440)
	app.Frame()
	if before.w != 720 || before.h != 440-52-sessionStripSize || s.viewport.size != before || s.viewport.pending != (viewportSize{}) {
		t.Fatalf("opening panel resized terminal: before=%+v after=%+v", before, s.viewport)
	}
	for _, text := range []string{"运行时间", "4.0 GiB / 8.0 GiB", "磁盘分区", "eth0", "↓12KB/s", "5 分钟峰值 12KB/s", "未读取到显卡数据"} {
		if !app.HasText(text) {
			t.Fatalf("missing %q in %v", text, app.Texts())
		}
	}
	if err := app.Click("CPU监控"); err != nil || !app.HasText("CPU使用率趋势") {
		t.Fatalf("CPU tab: %v %v", err, app.Texts())
	}
	if slices.Contains(app.Texts(), "100%") || slices.Contains(app.Texts(), "0%") {
		t.Fatal("CPU chart still shows Y ticks")
	}
	app.ClickAt(180, 160)
	app.Key(0, ui.KeyEscape)
	if w.monitor.details == nil {
		t.Fatal("panel intercepted terminal Escape")
	}
	app.Press(720, 260)
	app.Move(660, 260)
	app.Release(660, 260)
	if w.monitor.width != monitorDefaultWidth+60 {
		t.Fatalf("divider width: %v", w.monitor.width)
	}
	for _, tc := range []struct{ tab, want string }{
		{"内存", "4.0 GiB / 8.0 GiB（50%）"},
		{"显卡", "未读取到显卡数据"},
	} {
		if err := app.Click(tc.tab + "监控"); err != nil || !app.HasText(tc.want) {
			t.Fatalf("%s: %v %v", tc.tab, err, app.Texts())
		}
	}
	app.Key(0, ui.KeyEscape)
	if w.monitor.details != nil || !app.HasText("服务器详情") {
		t.Fatal("Escape did not restore the rail")
	}
	s.monitor.unsupported = true
	app.Frame()
	if app.HasText("服务器详情") {
		t.Fatal("non-Linux host has a monitor button")
	}
}

func TestMonitorHistoryAndWindowPlacement(t *testing.T) {
	var m sessionMonitor
	start := time.Now()
	for i := range 101 {
		m.record(monitorReading{at: start.Add(time.Duration(i) * monitorInterval), sample: hostmonitor.Sample{CPU: hostmonitor.CPU{Percent: 0}}})
	}
	last := m.history[len(m.history)-1]
	if len(m.history) != 61 || last.at.Sub(m.history[0].at) != monitorHistoryWindow || last.cpu != 0 || last.memory != -1 {
		t.Fatalf("invalid history len=%d, last=%+v", len(m.history), last)
	}
	m.record(monitorReading{at: last.at.Add(time.Second), err: errors.New("timeout")})
	if p := m.history[len(m.history)-1]; p.cpu != -1 || p.memory != -1 || p.gpu != -1 || p.rx != -1 || p.tx != -1 {
		t.Fatal("sampling error became a zero reading")
	}
	parent := mygo.Rectangle{X: -1680, Y: 42, Width: 1000, Height: 700}
	area := mygo.Rectangle{X: -1920, Y: 25, Width: 1920, Height: 1000}
	b := monitorWindowBounds(parent, area, monitorDefaultWidth)
	if b.X != parent.X || b.Width-monitorDefaultWidth+monitorRailWidth != parent.Width || b.Y != parent.Y || b.Height != parent.Height {
		t.Fatalf("shell changed: %+v", b)
	}
	parent.X = -1100
	b = monitorWindowBounds(parent, area, monitorDefaultWidth)
	if b.X+b.Width != 0 || b.Width != parent.Width+monitorDefaultWidth-monitorRailWidth {
		t.Fatalf("escaped work area: %+v", b)
	}
	d := monitorPanel{before: parent, expanded: b}
	if d.restoreBounds(b) != parent {
		t.Fatal("closing did not restore the original bounds")
	}
	b.Width -= 100
	if d.restoreBounds(b) != b {
		t.Fatal("closing discarded a manual resize")
	}
	parent.Width = area.Width
	if monitorWindowBounds(parent, area, monitorDefaultWidth) != parent {
		t.Fatal("full-width window changed")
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
