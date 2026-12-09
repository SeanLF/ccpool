package statusline

import (
	"fmt"
	"strings"

	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/settings"
)

const days = 7

var heights = [...]string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}

func tintRGB(d int) [3]uint8 {
	first := max(rb.RoundToInt(settings.Rules().Margin), 1)
	t := min(max(float64(d-first)/9, 0), 1)
	lo, hi := [3]float64{210, 150, 150}, [3]float64{255, 70, 70}
	var c [3]uint8
	for i := range c {
		c[i] = uint8(rb.RoundToInt(lo[i] + (hi[i]-lo[i])*t))
	}
	return c
}

func hexRGB(c [3]uint8) string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

func cellFill(usedFrac float64, k int) int {
	f := min(max(usedFrac*days-float64(k), 0), 1)
	n := rb.RoundToInt(f * 8)
	if n == 0 && f > 1e-9 {
		n = 1
	}
	return n
}

func paceCell(paceFrac float64) (int, int) {
	if paceFrac < 0 {
		return -1, 0
	}
	pk := min(int(paceFrac*days), days-1)
	return pk, min(rb.RoundToInt((paceFrac*days-float64(pk))*8), 8)
}

func dayBar(usedFrac, paceFrac float64, d int, pal palette) string {
	pk, paceN := paceCell(paceFrac)
	ahead := d >= 1
	fg, bg := pal.tint(d, false), pal.tint(d, true)
	var b strings.Builder
	for k := range days {
		n := cellFill(usedFrac, k)
		switch {
		case n == 0 && k <= pk:
			b.WriteString(pal.dim + "▁" + pal.reset)
		case n == 0:
			b.WriteString(pal.dim + "·" + pal.reset)
		case ahead && k == pk && n == 8 && paceN > 0 && paceN < 8 && bg != "":
			b.WriteString(pal.fill + bg + heights[paceN] + pal.reset)
		case ahead && (k > pk || k == pk && n > paceN):
			b.WriteString(fg + heights[n] + pal.reset)
		default:
			b.WriteString(pal.fill + heights[n] + pal.reset)
		}
	}
	return b.String()
}
