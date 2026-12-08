package statusline

import "testing"

func TestTickBar(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	pal := loadPalette()
	cases := []struct {
		name       string
		used, pace float64
		want       string
	}{
		{"under", 72, 82.7, "▄▄▄▄▄▄│▁"},
		{"on pace", 50, 50, "▄▄▄▄│▁▁▁"},
		{"ahead: tick stays, overage after it", 55, 50, "▄▄▄▄│▖▁▁"},
		{"ahead: overage spans cells", 63, 45, "▄▄▄│▄▁▁▁"},
		{"ahead: tick in last cell", 99, 90, "▄▄▄▄▄▄▄│"},
		{"under: tick outranks a half-cell fill end", 30, 34, "▄▄│▁▁▁▁▁"},
		{"under: tick outranks a full cell", 21.9, 24.9, "▄│▁▁▁▁▁▁"},
		{"no reset known: no tick", 45, -100, "▄▄▄▖▁▁▁▁"},
		{"capped", 100, 97, "▄▄▄▄▄▄▄▄"},
		{"fresh week", 0, 1, "│▁▁▁▁▁▁▁"},
		{"first night ahead", 8, 3, "│▖▁▁▁▁▁▁"},
	}
	for _, c := range cases {
		d := paceDelta(c.used, c.pace/100)
		if got := tickBar(c.used/100, c.pace/100, d >= 1, pal); got != c.want {
			t.Errorf("%s: tickBar(%v,%v) = %q, want %q", c.name, c.used, c.pace, got, c.want)
		}
	}
}

func TestTickBarRedPastTick(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "")
	t.Setenv("CCPOOL_COLOR", "")
	pal := loadPalette()
	got := tickBar(0.55, 0.50, true, pal)
	want := "▄" + pal.reset + "▄" + pal.reset + "▄" + pal.reset + "▄" + pal.reset + "│" + pal.red + "▖" + pal.reset +
		pal.dim + "▁" + pal.reset + pal.dim + "▁" + pal.reset
	if got != want {
		t.Errorf("got %q, want %q", got, want)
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
		{"under", 39, 7 * 86400 / 2, "11%↓"},
		{"over", 55, 7 * 86400 / 2, pal.red + "5%↑" + pal.reset},
		{"on budget", 50, 7 * 86400 / 2, ""},
		{"capped", 100, 7 * 86400 / 2, ""},
		{"burn down", 50, 6 * 3600, pal.yellow + "46%↓" + pal.reset},
	}
	for _, c := range cases {
		now := reset - c.left
		pace := float64(week-c.left) / week
		d := paceDelta(c.used, pace)
		if got := verdict(c.used, d, reset, now, pal); got != c.want {
			t.Errorf("%s: verdict = %q, want %q (d=%d)", c.name, got, c.want, d)
		}
	}
}
