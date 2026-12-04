package localshell

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/egoist/mygo/plugins/terminal"
)

// Options configures a local login shell. An empty path keeps MyGo's default
// shell selection and login behavior. An explicit path must appear in Available.
func Options(path string) (terminal.Options, error) {
	return options(path, shellRegistry)
}

func options(path, registry string) (terminal.Options, error) {
	if path == "" {
		// Leave Command empty so MyGo runs its normal login-shell launch.
		// If SHELL wasn't inherited, tell children the Unix default MyGo uses.
		if os.Getenv("SHELL") == "" {
			switch runtime.GOOS {
			case "darwin":
				return terminal.Options{Env: []string{"SHELL=/bin/zsh"}}, nil
			case "linux":
				return terminal.Options{Env: []string{"SHELL=/bin/sh"}}, nil
			}
		}
		return terminal.Options{}, nil
	}
	if !filepath.IsAbs(path) || !slices.Contains(available(registry), path) {
		return terminal.Options{}, fmt.Errorf("本地 Shell %q 未在 /etc/shells 中登记或不可执行", path)
	}

	name := filepath.Base(path)
	var command []string
	if name == "fish" || name == "nu" {
		// These shells expose login startup through a documented CLI flag.
		command = []string{path, "--login"}
	} else {
		// MyGo's explicit Command has no separate argv[0] field. Use exec
		// to set the conventional login name, including for csh and tcsh.
		// -p ignores Bash's startup environment; the path is passed as data.
		command = []string{"/bin/bash", "-p", "-c", `exec -a "$1" "$2"`, "localshell", "-" + name, path}
	}
	return terminal.Options{Command: command, Env: []string{"SHELL=" + path}}, nil
}
