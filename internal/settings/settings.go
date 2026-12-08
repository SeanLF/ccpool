package settings

import (
	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/profile"
	"github.com/SeanLF/ccpool/internal/runway"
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

func HistoryMinInterval() int {
	return env.Int("CCPOOL_HISTORY_MIN_INTERVAL", 60)
}

func Profile() profile.Config {
	return profile.Parse(
		env.String("CCPOOL_PACE_PROFILE", "even"),
		env.String("CCPOOL_WORK_DAYS", ""),
		env.String("CCPOOL_WAKE_HOURS", ""),
		env.String("CCPOOL_PACE_WEIGHTS", ""),
		env.String("CCPOOL_PACE_HOUR_WEIGHTS", ""),
		env.Float("CCPOOL_PACE_FLOOR", 0.15),
	)
}

func Runway() runway.Thresholds {
	return runway.Thresholds{
		Fast:       env.Float("CCPOOL_RUNWAY_FAST", 1.5),
		Slow:       env.Float("CCPOOL_RUNWAY_SLOW", 0.7),
		MinDensity: env.Float("CCPOOL_RUNWAY_MIN_DENSITY", 0.5),
	}
}
