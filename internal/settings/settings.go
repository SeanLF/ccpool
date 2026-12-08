package settings

import (
	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/pool"
)

func Rules() pool.Rules {
	return pool.Rules{
		Margin:          env.Float("CCPOOL_PACE_MARGIN", 3),
		Coast:           env.Int64("CCPOOL_COAST_SECS", 43200),
		BurnDownForfeit: env.Float("CCPOOL_CHECK_BURNDOWN_FORFEIT", 15),
	}
}

func Stale() int64 {
	return env.Int64("CCPOOL_STALE_SECS", 120)
}
