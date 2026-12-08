package pool

import (
	"math"
	"testing"
)

func TestForfeitAndBurnDown(t *testing.T) {
	const now = int64(1_000_000)
	day := int64(86400)
	cases := []struct {
		name string
		wk   Window
		want float64
		burn bool
	}{
		// 50 left, 3.5d to reset: 50 - 3.5*100/7 = 0
		{"mid-week on pace", Window{Used: 50, Reset: now + 7*day/2}, 0, false},
		// 80 left, 2d to reset: 80 - 2*100/7
		{"mid-week ahead of spend", Window{Used: 20, Reset: now + 2*day}, 80 - 200.0/7.0, true},
		// 15 left, reset now: exactly the threshold
		{"threshold exact", Window{Used: 85, Reset: now}, 15, true},
		{"just under threshold", Window{Used: 86, Reset: now}, 14, false},
		// used past 100: wkLeft clamps to 0
		{"over 100 used", Window{Used: 120, Reset: now + day}, -100.0 / 7.0, false},
		// reset in the past: daysToReset clamps to 0
		{"reset in past", Window{Used: 60, Reset: now - 3*day}, 40, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := Forfeit(c.wk, now); math.Abs(got-c.want) > 1e-9 {
				t.Errorf("Forfeit = %v, want %v", got, c.want)
			}
			if got := BurnDown(c.wk, now); got != c.burn {
				t.Errorf("BurnDown = %v, want %v", got, c.burn)
			}
		})
	}
}
