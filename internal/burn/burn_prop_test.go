package burn

import (
	"testing"

	"pgregory.net/rapid"
)

func TestProjectBurnNonNegative(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		n := rapid.IntRange(2, 40).Draw(t, "n")
		reset := rapid.Float64Range(1e9, 2e9).Draw(t, "reset")
		cur := rapid.Int64Range(1_000_000_000, 1_500_000_000).Draw(t, "t0")

		entries := make([]Entry, n)
		for i := range n {
			cur += rapid.Int64Range(1, 7200).Draw(t, "dt")
			entries[i] = Entry{
				"t":        cur,
				"wk":       rapid.Float64Range(0, 100).Draw(t, "wk"),
				"wk_reset": reset,
			}
		}

		p, ok := Project(Envelope(entries, "wk", "wk_reset"))
		if !ok {
			return
		}
		if p.BurnPerH < 0 {
			t.Fatalf("negative burn rate %v", p.BurnPerH)
		}
		if p.HoursToCap < 0 {
			t.Fatalf("negative hours-to-cap %v (last wk=%v)", p.HoursToCap, p.Wk)
		}
	})
}
