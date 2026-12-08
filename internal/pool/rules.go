package pool

import "github.com/SeanLF/ccpool/internal/env"

type Rules struct {
	Margin          float64
	Coast           int64
	BurnDownForfeit float64
}

func LoadRules() Rules {
	return Rules{
		Margin:          env.Float("CCPOOL_PACE_MARGIN", 3),
		Coast:           env.Int64("CCPOOL_COAST_SECS", 43200),
		BurnDownForfeit: env.Float("CCPOOL_CHECK_BURNDOWN_FORFEIT", 15),
	}
}

func (r Rules) Ahead(p Pace) bool { return p.Delta > r.Margin }

func (r Rules) Behind(p Pace) bool { return p.Delta < -r.Margin }

func (r Rules) Coasting(p Pace) bool { return p.ToReset < r.Coast }

func (r Rules) PaceWarn(p Pace) bool { return p.Delta > r.Margin && p.ToReset > r.Coast }

func (r Rules) BurnDown(wk Window, now int64) bool {
	return Forfeit(wk, now) >= r.BurnDownForfeit
}
