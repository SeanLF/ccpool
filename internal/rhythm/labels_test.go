package rhythm

import "testing"

func TestDaysLabel(t *testing.T) {
	for in, want := range map[string]string{"1-5": "Mon-Fri", "1,3-4": "Mon, Wed-Thu", "9": "9"} {
		if got := DaysLabel(in); got != want {
			t.Errorf("DaysLabel(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHoursLabel(t *testing.T) {
	t.Setenv("CCPOOL_CLOCK", "24")
	for in, want := range map[string]string{"9-17": "09:00-17:00", "22-24": "22:00-00:00", "17-9": "17-9"} {
		if got := HoursLabel(in); got != want {
			t.Errorf("HoursLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
