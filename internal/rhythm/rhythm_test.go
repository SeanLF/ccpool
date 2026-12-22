package rhythm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLineTS(t *testing.T) {
	cases := []struct {
		name   string
		line   string
		y      int
		h      int
		wantOK bool
	}{
		{"clean", `{"type":"user","timestamp":"2026-07-20T11:30:00Z"}`, 2026, 11, true},
		{"nested-first", `{"toolUseResult":{"timestamp":"pending"},"timestamp":"2026-07-20T09:05:00Z"}`, 2026, 9, true},
		{"non-digit", `{"timestamp":"20xx-07-20T11:30:00Z"}`, 0, 0, false},
		{"truncated", `{"timestamp":"2026-07-2`, 0, 0, false},
		{"absent", `{"type":"summary"}`, 0, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ts, ok := lineTS([]byte(c.line))
			y, h := ts.Year(), ts.Hour()
			if ok != c.wantOK || (ok && (y != c.y || h != c.h)) {
				t.Errorf("lineTS: got (y=%d,h=%d,ok=%v), want (y=%d,h=%d,ok=%v)", y, h, ok, c.y, c.h, c.wantOK)
			}
		})
	}
}

func TestDetectLowRIsEven(t *testing.T) {
	var hours [24]int
	var wdays [7]int
	profile, wd, wh := Detect(0.0, hours, wdays)
	if profile != "even" || wd != "" || wh != "" {
		t.Errorf("low R: got (%q,%q,%q), want (even,,)", profile, wd, wh)
	}
}

func allDaysActive() [7]int { return [7]int{10, 10, 10, 10, 10, 10, 10} }

func TestDetectHighRWorkhours(t *testing.T) {
	var hours [24]int
	hours[12] = 100

	profile, wd, wh := Detect(1.0, hours, allDaysActive())
	if profile != "workhours" || wd != "" || wh != "12-13" {
		t.Errorf("high R, all days: got (%q,%q,%q), want (workhours,,12-13)", profile, wd, wh)
	}
}

func TestDetectHighRWeekdays(t *testing.T) {
	var hours [24]int
	hours[12] = 100
	var wdays [7]int
	wdays[1], wdays[2], wdays[3], wdays[4], wdays[5] = 10, 10, 10, 10, 10

	profile, wd, wh := Detect(1.0, hours, wdays)
	if profile != "weekdays" || wd != "1-5" || wh != "12-13" {
		t.Errorf("high R, Mon-Fri: got (%q,%q,%q), want (weekdays,1-5,12-13)", profile, wd, wh)
	}
}

func TestDetectHighRCustom(t *testing.T) {
	var hours [24]int
	hours[12] = 100
	var wdays [7]int
	wdays[0], wdays[6] = 10, 10

	profile, wd, wh := Detect(1.0, hours, wdays)
	if profile != "custom" || wd != "0,6" || wh != "12-13" {
		t.Errorf("high R, weekend-only: got (%q,%q,%q), want (custom,0\\,6,12-13)", profile, wd, wh)
	}
}

func TestDetectHighRStraddlesMidnight(t *testing.T) {
	var hours [24]int
	for _, h := range []int{22, 23, 0, 1, 2} {
		hours[h] = 10
	}

	profile, wd, wh := Detect(1.0, hours, allDaysActive())
	if profile != "even" || wd != "" || wh != "" {
		t.Errorf("high R, straddles midnight: got (%q,%q,%q), want (even,,)", profile, wd, wh)
	}
}

func TestHoursKeepTheClockTimeOfTheirOwnDay(t *testing.T) {
	savedLocal := time.Local
	t.Cleanup(func() { time.Local = savedLocal })
	cases := []struct {
		name, zone string
		now        time.Time
	}{
		{"clocks went back in the window", "America/New_York", time.Date(2026, 11, 14, 17, 0, 0, 0, time.UTC)},
		{"clocks went forward in the window", "America/New_York", time.Date(2026, 3, 21, 17, 0, 0, 0, time.UTC)},
		{"half-hour zone", "Asia/Kolkata", time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			loc := loadZone(t, c.zone)
			time.Local = loc
			var b strings.Builder
			var want [24]int
			end := c.now.In(loc)
			for back := 1; back <= 28; back++ {
				day := time.Date(end.Year(), end.Month(), end.Day()-back, 0, 0, 0, 0, loc)
				if wd := day.Weekday(); wd == time.Saturday || wd == time.Sunday {
					continue
				}
				for h := 9; h < 17; h++ {
					ts := time.Date(day.Year(), day.Month(), day.Day(), h, 15, 0, 0, loc)
					b.WriteString(`{"timestamp":"` + ts.UTC().Format(time.RFC3339) + `"}` + "\n")
					want[h]++
				}
			}
			projects := t.TempDir()
			if err := os.WriteFile(filepath.Join(projects, "s.jsonl"), []byte(b.String()), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Setenv("CCPOOL_PROJECTS", projects)

			got := Read(c.now.Unix())
			if got.Hours != want {
				t.Errorf("hours:\n got %v\nwant %v", got.Hours, want)
			}
			profile, days, hours := Detect(got.R, got.Hours, got.Wdays)
			if profile != "weekdays" || days != "1-5" || hours != "9-17" {
				t.Errorf("pace: got (%q,%q,%q), want (weekdays,1-5,9-17)", profile, days, hours)
			}
		})
	}
}
