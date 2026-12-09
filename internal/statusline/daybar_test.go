package statusline

import "testing"

func TestDayBarShapes(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	pal := loadPalette()
	cases := []struct {
		name       string
		used, pace float64
		want       string
	}{
		{"under: today's cell part spent, future dotted", 76, 84, "█████▃·"},
		{"a day banked: empty spendable cell", 50, 70, "███▄▁··"},
		{"fresh week", 0, 1, "▁······"},
		{"no reset known: no today", 45, -1, "███▁···"},
		{"capped", 100, 97, "███████"},
		{"over, no colour: shape only", 64, 53.6, "████▄··"},
	}
	for _, c := range cases {
		d := paceDelta(c.used, c.pace/100)
		if got := dayBar(c.used/100, c.pace/100, d, pal); got != c.want {
			t.Errorf("%s: dayBar(%v,%v) = %q, want %q", c.name, c.used, c.pace, got, c.want)
		}
	}
}

func TestDayBarOverageColour(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "")
	t.Setenv("CCPOOL_COLOR", "")
	t.Setenv("CCPOOL_BAR_COLOR", "")
	pal := loadPalette()
	deep, faint := "245;88;88", "210;150;150"
	fg := func(rgb, g string) string { return "\x1b[38;2;" + rgb + "m" + g + pal.reset }
	bg := func(rgb, g string) string { return "\x1b[48;2;" + rgb + "m" + g + pal.reset }
	cell := func(g string) string { return g + pal.reset }
	cases := []struct {
		name       string
		used, pace float64
		want       string
	}{
		{
			"+2 inside today's cell: faint glyph, no split", 39.4, 37.4,
			cell("█") + cell("█") + fg(faint, "▆") + pal.dim + "·" + pal.reset + pal.dim + "·" + pal.reset + pal.dim + "·" + pal.reset + pal.dim + "·" + pal.reset,
		},
		{
			"+10 past today's top: split cell, then a deeper red", 64, 53.6,
			cell("█") + cell("█") + cell("█") + bg(deep, "▆") + fg(deep, "▄") + pal.dim + "·" + pal.reset + pal.dim + "·" + pal.reset,
		},
		{
			"on pace: no colour", 50, 50,
			cell("█") + cell("█") + cell("█") + cell("▄") + pal.dim + "·" + pal.reset + pal.dim + "·" + pal.reset + pal.dim + "·" + pal.reset,
		},
	}
	for _, c := range cases {
		d := paceDelta(c.used, c.pace/100)
		if got := dayBar(c.used/100, c.pace/100, d, pal); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestTintScalesWithOverage(t *testing.T) {
	cases := []struct {
		d    int
		want [3]uint8
	}{
		{0, [3]uint8{210, 150, 150}},
		{3, [3]uint8{210, 150, 150}},
		{4, [3]uint8{215, 141, 141}},
		{12, [3]uint8{255, 70, 70}},
		{40, [3]uint8{255, 70, 70}},
	}
	for _, c := range cases {
		if got := tintRGB(c.d); got != c.want {
			t.Errorf("tintRGB(%d) = %v, want %v", c.d, got, c.want)
		}
	}
}

func TestVerdict(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "")
	t.Setenv("CCPOOL_COLOR", "")
	pal := loadPalette()
	const reset = int64(1_800_000_000)
	cases := []struct {
		name string
		used float64
		left int64
		want string
	}{
		{"under", 39, 7 * 86400 / 2, pal.quiet("11%↓")},
		{"over", 55, 7 * 86400 / 2, pal.tint(5, false) + "5%↑" + pal.reset},
		{"slightly over", 52, 7 * 86400 / 2, pal.quiet("2%↑")},
		{"over, but resets in hours", 99, 6 * 3600, pal.quiet("3%↑")},
		{"on budget", 50, 7 * 86400 / 2, ""},
		{"capped", 100, 7 * 86400 / 2, ""},
		{"burn down", 50, 6 * 3600, pal.yellow + "46%↓" + pal.reset},
	}
	for _, c := range cases {
		now := reset - c.left
		pace := float64(week-c.left) / week
		d := paceDelta(c.used, pace)
		if got := verdict(c.used, d, needsYou(c.used, reset, now), reset, now, pal); got != c.want {
			t.Errorf("%s: verdict = %q, want %q (d=%d)", c.name, got, c.want, d)
		}
	}
}

func TestDayBarEdgeCases(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	pal := loadPalette()
	cases := []struct {
		name       string
		used, pace float64
		want       string
	}{
		{"empty week, reset tomorrow: every day spendable", 0, 600.0 / 7, "▁▁▁▁▁▁▁"},
		{"full week on day 1", 100, 100.0 / 7, "███████"},
		{"over the cap on day 3", 130, 300.0 / 7, "███████"},
		{"just reset", 0, 1, "▁······"},
		{"last hour, nearly spent", 97, 99.5, "██████▆"},
		{"negative used", -5, 50, "▁▁▁▁···"},
		{"absurd used", 1e308, 50, "███████"},
		{"absurd negative used", -1e308, 50, "▁▁▁▁···"},
	}
	for _, c := range cases {
		d := paceDelta(c.used, c.pace/100)
		if got := dayBar(c.used/100, c.pace/100, d, pal); got != c.want {
			t.Errorf("%s: dayBar = %q, want %q", c.name, got, c.want)
		}
		if _, err := drawBar(c.used/100, c.pace/100, d); err != nil {
			t.Errorf("%s: drawBar: %v", c.name, err)
		}
	}
}

func TestPaceDeltaClampsAbsurdValues(t *testing.T) {
	cases := []struct {
		used, pace float64
		want       int
	}{
		{1e308, 0.5, 999},
		{-1e308, 0.5, -999},
		{55, 0.5, 5},
	}
	for _, c := range cases {
		if got := paceDelta(c.used, c.pace); got != c.want {
			t.Errorf("paceDelta(%g, %g) = %d, want %d", c.used, c.pace, got, c.want)
		}
	}
}

func TestVerdictOnAbsurdUsage(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	pal := loadPalette()
	if got := verdict(-1e308, paceDelta(-1e308, 0.5), false, 1<<40, 0, pal); got != "999%↓" {
		t.Errorf("verdict = %q, want 999%%↓", got)
	}
}

func TestPctCapsAbsurdValues(t *testing.T) {
	for n, want := range map[int]string{5: " 5%", 130: "130%", 999: "999%", 1000: ">999%", 1 << 40: ">999%"} {
		if got := pct(n); got != want {
			t.Errorf("pct(%d) = %q, want %q", n, got, want)
		}
	}
}
