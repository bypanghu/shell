package workspace

import (
	"strconv"
	"strings"
	"testing"

	"cyros.com/shell/internal/config"
	"github.com/nsgo-dev/nsgo/core"
)

func TestTerminalGutterFollowsBufferAndHeight(t *testing.T) {
	for _, paste := range []bool{false, true} {
		t.Run("rightClickPaste="+strconv.FormatBool(paste), func(t *testing.T) {
			prefs := config.Defaults()
			prefs.LineNumbers, prefs.RightClickPaste = true, paste
			app, term, _, _ := startTerminalView(t, prefs)
			check := func(first int) int {
				t.Helper()
				app.Settle()
				_, rows := term.Size()
				count := 0
				for _, op := range app.Find("id:terminal-line-numbers").Ops {
					if op.Text == "" {
						continue
					}
					if want := strconv.Itoa(first + count); op.Text != want {
						t.Fatalf("label %d = %q, want %q", count, op.Text, want)
					}
					count++
				}
				if count != rows {
					t.Fatalf("%d labels for %d grid rows", count, rows)
				}
				return rows
			}
			initial := check(1)
			app.Resize(420, 520)
			app.Advance(terminalResizeDelay)
			if n := check(1); n <= initial {
				t.Fatalf("growing height left %d rows (was %d)", n, initial)
			}
			app.Resize(420, 220)
			app.Advance(terminalResizeDelay)
			rows := check(1)
			if rows >= initial {
				t.Fatalf("shrinking height left %d rows (was %d)", rows, initial)
			}
			term.Feed([]byte(strings.Repeat("line\r\n", 120)))
			check(122 - rows) // 120 completed lines and the current blank line
			app.ScrollTo("id:terminal-scroll", core.Point{})
			check(1)
		})
	}
}
