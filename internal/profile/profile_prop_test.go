package profile

import (
	"testing"

	"pgregory.net/rapid"
)

func TestElapsedFractionInUnitInterval(t *testing.T) {
	rapid.Check(t, func(t *rapid.T) {
		windowStart := rapid.Int64Range(0, 2_000_000_000).Draw(t, "windowStart")
		span := rapid.Int64Range(1, 30*86400).Draw(t, "span")
		reset := windowStart + span

		now := rapid.Int64Range(windowStart-span, reset+span).Draw(t, "now")

		cfg := drawConfig(t)
		f := cfg.ElapsedFraction(windowStart, now, reset)
		if !(f >= 0 && f <= 1) {
			t.Fatalf("ElapsedFraction=%v out of [0,1]: start=%d now=%d reset=%d cfg=%+v", f, windowStart, now, reset, cfg)
		}
	})
}

func drawConfig(t *rapid.T) Config {
	days := map[int]bool{}
	for d := 0; d <= 6; d++ {
		if rapid.Bool().Draw(t, "day") {
			days[d] = true
		}
	}
	cfg := Config{
		Days:  days,
		H0:    rapid.IntRange(0, 24).Draw(t, "h0"),
		H1:    rapid.IntRange(0, 24).Draw(t, "h1"),
		Floor: 0.15,
	}
	if rapid.Bool().Draw(t, "custom") {
		cfg.DayWeights = drawWeights(t, 7)
		cfg.HourWeights = drawWeights(t, 24)
	}
	return cfg
}

func drawWeights(t *rapid.T, n int) []float64 {
	w := make([]float64, n)
	g := rapid.Float64Range(0, 5)
	for i := range w {
		w[i] = g.Draw(t, "weight")
	}
	return w
}
