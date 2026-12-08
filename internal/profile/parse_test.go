package profile

import (
	"testing"
	"time"
)

func TestParseHugeDayRangeIsBounded(t *testing.T) {
	done := make(chan Config, 1)
	go func() { done <- Parse("weekdays", "0-2000000000", "", "", "", 0.15) }()
	select {
	case c := <-done:
		for d := 0; d <= 6; d++ {
			if !c.Days[d] {
				t.Errorf("day %d missing from a 0-2000000000 range", d)
			}
		}
		if len(c.Days) != 7 {
			t.Errorf("Days has %d entries, want 7", len(c.Days))
		}
	case <-time.After(time.Second):
		t.Fatal("Parse took over a second on a huge day range; the statusline would hang")
	}
}

func FuzzParse(f *testing.F) {
	for _, s := range [][5]string{
		{"even", "", "", "", ""},
		{"weekdays", "1-5", "9-17", "", ""},
		{"custom", "0-6", "0-24", "1,1,1,1,1,0.5,0.5", "1"},
		{"workhours", "-3-9", "25-2", "x", ",,,"},
		{"weekdays", "0-999999", "-1--5", "NaN", "Inf"},
	} {
		f.Add(s[0], s[1], s[2], s[3], s[4])
	}
	f.Fuzz(func(t *testing.T, name, days, wake, dayW, hourW string) {
		c := Parse(name, days, wake, dayW, hourW, 0.15)
		if len(c.Days) > 7 {
			t.Fatalf("Days has %d entries from %q", len(c.Days), days)
		}
		_ = c.ElapsedFraction(0, 3*86400, 7*86400)
	})
}
