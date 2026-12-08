package workspace

import (
	"slices"
	"testing"

	"cyros.com/shell/internal/config"
	"github.com/egoist/mygo/ui"
)

func TestMyGoTabActionsAndSessionLifecycle(t *testing.T) {
	prefs := defaultTerminalSettings()
	first, _ := testTerminal(t, terminalPreferencesOf(prefs))
	remote, peer := testTerminal(t, terminalPreferencesOf(prefs))
	last, _ := testTerminal(t, terminalPreferencesOf(prefs))
	first.name, remote.name, last.name = "Local Shell", "test remote", "last terminal"
	remote.id, last.id = 2, 3
	profile := config.Profile{Label: remote.name, Host: "2001:db8::5", User: "tester", Port: 2222}
	remote.source = sshSource(profile, false)
	changed := profile
	changed.Host = "other.invalid"
	prefs.Profiles = []config.Profile{changed}
	w := &workspace{settings: prefs, sessions: []*session{first, remote, last}, active: first}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			w.sessionStrip(c)
			w.terminalPage(c)
		})
	}, 500, 340)
	if err := tt.Click("新建会话"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Menu(); !slices.Equal(got, []string{"Local Terminal", "-", "test remote · tester@other.invalid:2222"}) {
		t.Fatalf("new session menu: %v", got)
	}
	tt.CloseMenu()
	if err := tt.RightClick(remote.name); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("复制 IP"); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != profile.Host {
		t.Fatalf("copied %q, want original address %q", got, profile.Host)
	}
	if _, _, ok := remote.savedProfile(prefs.Profiles); ok {
		t.Fatal("duplicate would connect to a changed endpoint")
	}
	if err := tt.Click(remote.name); err != nil {
		t.Fatal(err)
	}
	if w.active != remote {
		t.Fatal("click did not activate remote tab")
	}
	remote.term.Feed([]byte("retain transcript"))
	if err := peer.Close(); err != nil {
		t.Fatal(err)
	}
	awaitExit(t, remote)
	tt.Frame()
	if _, ok := tt.Find(remote.tabLabel()); !ok || w.active != remote || !remote.exited() {
		t.Fatal("endpoint exit did not retain the active tab with exit status")
	}
	if got, err := w.ShellContent(); err != nil || len(got) == 0 {
		t.Fatalf("exited tab lost its output: %q, %v", got, err)
	}
	if err := tt.RightClick(remote.tabLabel()); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("关闭左侧"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.sessions, []*session{remote, last}) || w.active != remote {
		t.Fatalf("close-left: sessions=%v, active=%v", w.sessions, w.active)
	}
	awaitExit(t, first)
	if err := tt.Click("关闭会话 " + remote.name); err != nil {
		t.Fatal(err)
	}
	if w.active != last || !slices.Equal(w.sessions, []*session{last}) {
		t.Fatal("closing the active tab did not select its neighbor")
	}
	w.closeSessions()
	awaitExit(t, last)
	if len(w.sessions) != 0 || w.active != nil {
		t.Fatal("workspace shutdown retained closed sessions")
	}
}
