package settings

import (
	"testing"

	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/runway"
)

func TestRules(t *testing.T) {
	t.Setenv("CCPOOL_PACE_MARGIN", "")
	t.Setenv("CCPOOL_COAST_SECS", "")
	t.Setenv("CCPOOL_CHECK_BURNDOWN_FORFEIT", "")
	if got, want := Rules(), (pool.Rules{Margin: 3, Coast: 43200, BurnDownForfeit: 15}); got != want {
		t.Errorf("defaults = %+v, want %+v", got, want)
	}
	t.Setenv("CCPOOL_PACE_MARGIN", "5.5")
	t.Setenv("CCPOOL_COAST_SECS", "100")
	t.Setenv("CCPOOL_CHECK_BURNDOWN_FORFEIT", "20")
	if got, want := Rules(), (pool.Rules{Margin: 5.5, Coast: 100, BurnDownForfeit: 20}); got != want {
		t.Errorf("override = %+v, want %+v", got, want)
	}
}

func clearProfileEnv(t *testing.T) {
	for _, k := range []string{"CCPOOL_PACE_PROFILE", "CCPOOL_WORK_DAYS", "CCPOOL_WAKE_HOURS", "CCPOOL_PACE_WEIGHTS", "CCPOOL_PACE_HOUR_WEIGHTS", "CCPOOL_PACE_FLOOR"} {
		t.Setenv(k, "")
	}
}

func TestProfileDefaults(t *testing.T) {
	clearProfileEnv(t)
	p := Profile()
	if !p.Uniform() || p.Floor != 0.15 || p.DayWeights != nil {
		t.Errorf("default = %+v, want uniform even with Floor 0.15", p)
	}
}

func TestProfileWorkhours(t *testing.T) {
	clearProfileEnv(t)
	t.Setenv("CCPOOL_PACE_PROFILE", "WorkHours")
	p := Profile()
	if !p.Scheduled() || p.H0 != 9 || p.H1 != 17 || p.Days[0] || !p.Days[1] || !p.Days[5] || p.Days[6] {
		t.Errorf("workhours = %+v, want Mon-Fri 9-17", p)
	}
}

func TestProfileCustomWeights(t *testing.T) {
	clearProfileEnv(t)
	t.Setenv("CCPOOL_PACE_PROFILE", "custom")
	t.Setenv("CCPOOL_PACE_WEIGHTS", "0.5,1,1,1,1,1,0")
	t.Setenv("CCPOOL_PACE_HOUR_WEIGHTS", "2")
	p := Profile()
	if len(p.DayWeights) != 7 || p.DayWeights[0] != 0.5 || p.DayWeights[6] != 0 || len(p.HourWeights) != 24 || p.HourWeights[0] != 2 || p.HourWeights[1] != 1 {
		t.Errorf("custom = %+v", p)
	}
}

func TestProfileFloorOverride(t *testing.T) {
	clearProfileEnv(t)
	t.Setenv("CCPOOL_PACE_FLOOR", "0.4")
	if got := Profile().Floor; got != 0.4 {
		t.Errorf("Floor = %v, want 0.4", got)
	}
}

func TestRunway(t *testing.T) {
	t.Setenv("CCPOOL_RUNWAY_FAST", "")
	t.Setenv("CCPOOL_RUNWAY_SLOW", "")
	t.Setenv("CCPOOL_RUNWAY_MIN_DENSITY", "")
	if got, want := Runway(), (runway.Thresholds{Fast: 1.5, Slow: 0.7, MinDensity: 0.5}); got != want {
		t.Errorf("defaults = %+v, want %+v", got, want)
	}
	t.Setenv("CCPOOL_RUNWAY_FAST", "2")
	t.Setenv("CCPOOL_RUNWAY_SLOW", "0.5")
	t.Setenv("CCPOOL_RUNWAY_MIN_DENSITY", "0.25")
	if got, want := Runway(), (runway.Thresholds{Fast: 2, Slow: 0.5, MinDensity: 0.25}); got != want {
		t.Errorf("override = %+v, want %+v", got, want)
	}
}

func TestHistoryMinInterval(t *testing.T) {
	t.Setenv("CCPOOL_HISTORY_MIN_INTERVAL", "")
	if got := HistoryMinInterval(); got != 60 {
		t.Errorf("default = %d, want 60", got)
	}
	t.Setenv("CCPOOL_HISTORY_MIN_INTERVAL", "5")
	if got := HistoryMinInterval(); got != 5 {
		t.Errorf("override = %d, want 5", got)
	}
}
