package workspace

import (
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

func parseColor(hex string) ui.Color {
	n, _ := strconv.ParseUint(strings.TrimPrefix(hex, "#"), 16, 24)
	return ui.RGB(uint8(n>>16), uint8(n>>8), uint8(n))
}

func tint(c, to ui.Color, amount uint32) ui.Color {
	amount = min(amount, 100)
	mix := func(from, to uint8) uint8 {
		return uint8((uint32(from)*(100-amount) + uint32(to)*amount) / 100)
	}
	return ui.RGB(mix(c.R, to.R), mix(c.G, to.G), mix(c.B, to.B))
}
