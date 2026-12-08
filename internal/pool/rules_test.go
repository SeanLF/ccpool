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

func TestLoadRules(t *testing.T) {
	t.Setenv("CCPOOL_PACE_MARGIN", "")
	t.Setenv("CCPOOL_COAST_SECS", "")
	t.Setenv("CCPOOL_CHECK_BURNDOWN_FORFEIT", "")
	if got, want := LoadRules(), (Rules{Margin: 3, Coast: 43200, BurnDownForfeit: 15}); got != want {
		t.Errorf("defaults = %+v, want %+v", got, want)
	}
	t.Setenv("CCPOOL_PACE_MARGIN", "5.5")
	t.Setenv("CCPOOL_COAST_SECS", "100")
	t.Setenv("CCPOOL_CHECK_BURNDOWN_FORFEIT", "20")
	if got, want := LoadRules(), (Rules{Margin: 5.5, Coast: 100, BurnDownForfeit: 20}); got != want {
		t.Errorf("override = %+v, want %+v", got, want)
	}
}
