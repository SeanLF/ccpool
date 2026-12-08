package pool

import "testing"

func TestRulesPace(t *testing.T) {
	r := Rules{Margin: 3, Coast: 43200, BurnDownForfeit: 15}
	cases := []struct {
		name                           string
		p                              Pace
		ahead, behind, coasting, pwarn bool
	}{
		{"well ahead", Pace{Delta: 10, ToReset: 100000}, true, false, false, true},
		{"delta equals margin", Pace{Delta: 3, ToReset: 100000}, false, false, false, false},
		{"just over margin", Pace{Delta: 3.01, ToReset: 100000}, true, false, false, true},
		{"negative margin boundary", Pace{Delta: -3, ToReset: 100000}, false, false, false, false},
		{"behind", Pace{Delta: -3.01, ToReset: 100000}, false, true, false, false},
		{"ahead at coast boundary", Pace{Delta: 10, ToReset: 43200}, true, false, false, false},
		{"ahead inside coast", Pace{Delta: 10, ToReset: 43199}, true, false, true, false},
		{"on pace", Pace{Delta: 0, ToReset: 100000}, false, false, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := r.Ahead(c.p); got != c.ahead {
				t.Errorf("Ahead = %v, want %v", got, c.ahead)
			}
			if got := r.Behind(c.p); got != c.behind {
				t.Errorf("Behind = %v, want %v", got, c.behind)
			}
			if got := r.Coasting(c.p); got != c.coasting {
				t.Errorf("Coasting = %v, want %v", got, c.coasting)
			}
			if got := r.PaceWarn(c.p); got != c.pwarn {
				t.Errorf("PaceWarn = %v, want %v", got, c.pwarn)
			}
		})
	}
}
