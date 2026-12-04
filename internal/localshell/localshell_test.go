package localshell

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
)

func TestAvailable(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a shell")
	last := filepath.Join(dir, "z-shell")
	alias := filepath.Join(dir, "alias")
	dangling := filepath.Join(dir, "dangling")
	missing := filepath.Join(dir, "missing")
	private := filepath.Join(dir, "private")
	writeFile(t, first, "", 0700)
	writeFile(t, last, "", 0700)
	writeFile(t, private, "", 0600)
	if err := os.Symlink(last, alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(missing, dangling); err != nil {
		t.Fatal(err)
	}

	registry := testRegistry(t, "# approved shells", "  ", last, "  "+first+" # comment", alias,
		first, "relative-shell", missing, private, dir, dangling)
	if got, want := available(registry), []string{first, alias, last}; !slices.Equal(got, want) {
		t.Fatalf("available = %q, want %q", got, want)
	}
	if got := available(missing); len(got) != 0 {
		t.Fatalf("missing registry yielded shells: %q", got)
	}
}

func TestOptionsDefault(t *testing.T) {
	t.Setenv("SHELL", "/not/necessarily/registered")
	opts, err := Options("")
	if err != nil || len(opts.Command) != 0 || len(opts.Env) != 0 {
		t.Fatalf("inherited default: command = %q, env = %q, error = %v", opts.Command, opts.Env, err)
	}

	t.Setenv("SHELL", "")
	opts, err = Options("")
	if err != nil || len(opts.Command) != 0 {
		t.Fatalf("unset default: command = %q, error = %v", opts.Command, err)
	}
	if runtime.GOOS == "darwin" && !slices.Equal(opts.Env, []string{"SHELL=/bin/zsh"}) {
		t.Fatalf("macOS default env = %q, want SHELL=/bin/zsh", opts.Env)
	}
}

func TestOptionsRejectUnapprovedOrUnavailable(t *testing.T) {
	dir := t.TempDir()
	approved := filepath.Join(dir, "sh")
	unapproved := filepath.Join(dir, "unapproved")
	private := filepath.Join(dir, "private")
	missing := filepath.Join(dir, "missing")
	writeFile(t, approved, "", 0700)
	writeFile(t, unapproved, "", 0700)
	writeFile(t, private, "", 0600)
	registry := testRegistry(t, approved, private, missing, dir)
	for _, path := range []string{"sh", " ", unapproved, private, missing, dir, dir + "/./sh"} {
		if _, err := options(path, registry); err == nil {
			t.Errorf("options(%q) accepted a path not available in the registry", path)
		}
	}
	if _, err := options(approved, registry); err != nil {
		t.Fatalf("registered executable: %v", err)
	}
	if err := os.Remove(approved); err != nil {
		t.Fatal(err)
	}
	if _, err := options(approved, registry); err == nil {
		t.Fatal("accepted a registered path after its executable was removed")
	}
}

func TestOptionsLoginFlags(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	for _, name := range []string{"fish", "nu"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), name)
			writeFile(t, path, "", 0700)
			opts, err := options(path, testRegistry(t, path))
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(opts.Command, []string{path, "--login"}) || !slices.Equal(opts.Env, []string{"SHELL=" + path}) {
				t.Fatalf("command = %q, env = %q", opts.Command, opts.Env)
			}
			if got := os.Getenv("SHELL"); got != "/bin/sh" {
				t.Fatalf("launch changed the app environment: SHELL=%q", got)
			}
		})
	}
}

func TestOptionsStartsTCShLogin(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("requires the macOS built-in tcsh")
	}
	home := t.TempDir()
	bin := filepath.Join(home, "bin '$")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(bin, "tcsh")
	if err := os.Symlink("/bin/tcsh", path); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(home, ".login"), "echo localshell-login-profile\n/usr/bin/printenv SHELL\n", 0600)
	t.Setenv("SHELL", "/bin/zsh")
	opts, err := options(path, testRegistry(t, path))
	if err != nil {
		t.Fatal(err)
	}
	opts.Dir = home
	opts.Env = append(opts.Env, "HOME="+home)
	term, err := terminal.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	defer term.Close()
	term.Resize(240, 24)
	deadline := time.Now().Add(3 * time.Second)
	for {
		text := term.Text()
		if strings.Contains(text, "localshell-login-profile") && strings.Contains(text, path) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("tcsh did not load .login with the selected SHELL; output: %q", text)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func testRegistry(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shells")
	writeFile(t, path, strings.Join(lines, "\n"), 0600)
	return path
}

func writeFile(t *testing.T, path, contents string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(contents), mode); err != nil {
		t.Fatal(err)
	}
}
