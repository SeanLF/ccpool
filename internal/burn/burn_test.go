package burn

import "testing"

func TestEnvelopeBucketsJitteredReset(t *testing.T) {
	const base = 1784163600
	entries := []Entry{
		{"t": int64(0), "wk": 90.0, "wk_reset": float64(base - 7*86400)},

		{"t": int64(1000), "wk": 10.0, "wk_reset": float64(base)},
		{"t": int64(4600), "wk": 20.0, "wk_reset": float64(base - 38)},
		{"t": int64(8200), "wk": 30.0, "wk_reset": float64(base + 2)},
		{"t": int64(11800), "wk": 40.0, "wk_reset": float64(base - 12)},

		{"t": int64(15400), "wk": 11.0, "wk_reset": float64(base + 4)},
	}

	out := Envelope(entries, "wk", "wk_reset")

	if len(out) != 5 {
		t.Fatalf("expected 5 current-window rows (real window + jitter + outlier), got %d", len(out))
	}

	for i, e := range out {
		if got := tof(e["wk_reset"]); got != float64(base+4) {
			t.Errorf("row %d: wk_reset = %v, want normalized max %d", i, got, base+4)
		}
	}

	if _, ok := Project(out); !ok {
		t.Fatalf("Project returned no projection: envelope collapsed and burn/runway would be dead")
	}
}
