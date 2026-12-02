// Package localshell discovers and configures local login shells.
package localshell

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const shellRegistry = "/etc/shells"

// Available returns the sorted, distinct executable shell paths approved in
// /etc/shells. Symlink names are preserved because shells can use their
// invocation name to select a compatibility mode.
func Available() []string {
	return available(shellRegistry)
}

func available(registry string) []string {
	f, err := os.Open(registry)
	if err != nil {
		return nil
	}
	defer f.Close()

	var paths []string
	seen := make(map[string]bool)
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		line, _, _ := strings.Cut(scan.Text(), "#")
		path := strings.TrimSpace(line)
		if !filepath.IsAbs(path) || seen[path] || !executable(path) {
			continue
		}
		seen[path] = true
		paths = append(paths, path)
	}
	if scan.Err() != nil {
		return nil
	}
	slices.Sort(paths)
	return paths
}

func executable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	// An absolute path is checked directly, without consulting PATH.
	_, err = exec.LookPath(path)
	return err == nil
}
