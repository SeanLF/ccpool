package settings

import (
	"testing"

	"github.com/SeanLF/ccpool/internal/pool"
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
