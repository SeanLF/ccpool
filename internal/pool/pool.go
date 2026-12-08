package pool

import (
	"math"

	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/profile"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/store"
)

const Week = 7 * 86400

const resetJitter = 300

func Stale() int64 {
	return env.Int64("CCPOOL_STALE_SECS", 120)
}

type Window struct {
	Used  float64
	Reset int64
}

func LoadSnapshots(s *store.Store) []map[string]any {
	if s == nil {
		return nil
	}
	snaps, st := s.Snapshots()
	if st != store.StateOK {
		return nil
	}
	return snaps
}

func GetWindow(snaps []map[string]any, key string, now, maxAhead int64) (Window, bool) {
	var lives []Window
	for _, d := range snaps {
		w := digNum(d, "rate_limits", key)
		if w == nil {
			continue
		}
		u, ok := rb.Num(w["used_percentage"])
		if !ok || u < 0 || u >= 10000 {
			continue
		}
		r, ok := rb.Num(w["resets_at"])
		if !ok {
			continue
		}
		reset := int64(r)
		if reset <= now || reset > now+maxAhead {
			continue
		}
		lives = append(lives, Window{Used: min(u, 100), Reset: reset})
	}
	if len(lives) == 0 {
		return Window{}, false
	}

	maxReset := lives[0].Reset
	for _, l := range lives {
		maxReset = max(maxReset, l.Reset)
	}
	maxUsed := 0.0
	for _, l := range lives {
		if maxReset-l.Reset <= resetJitter {
			maxUsed = max(maxUsed, l.Used)
		}
	}
	return Window{Used: maxUsed, Reset: maxReset}, true
}

func DataAge(snaps []map[string]any, now int64) (int64, bool) {
	var newest int64
	found := false
	for _, d := range snaps {
		if c, ok := rb.Num(d["captured_at"]); ok {
			if ci := int64(c); !found || ci > newest {
				newest, found = ci, true
			}
		}
	}
	if !found {
		return 0, false
	}
	return now - newest, true
}

type Pace struct {
	ElapsedPct float64
	Delta      float64
	ToReset    int64
}

func GetPace(used float64, reset, now int64) Pace {
	pct := profile.Load().ElapsedFraction(reset-Week, now, reset) * 100
	return Pace{ElapsedPct: pct, Delta: used - pct, ToReset: reset - now}
}

func Weekly(snaps []map[string]any, now int64) (Window, bool) {
	return GetWindow(snaps, "seven_day", now, Week+86400)
}

func FiveHour(snaps []map[string]any, now int64) (Window, bool) {
	return GetWindow(snaps, "five_hour", now, 6*3600)
}

func Reported(snaps []map[string]any, key string, within int64) bool {
	var newest int64
	for _, d := range snaps {
		if c, ok := rb.Num(d["captured_at"]); ok && digNum(d, "rate_limits") != nil {
			newest = max(newest, int64(c))
		}
	}
	for _, d := range snaps {
		c, ok := rb.Num(d["captured_at"])
		if !ok || newest-int64(c) > within {
			continue
		}
		if digNum(d, "rate_limits", key) != nil {
			return true
		}
	}
	return false
}

func digNum(m map[string]any, keys ...string) map[string]any {
	cur := m
	for _, k := range keys {
		next, ok := cur[k].(map[string]any)
		if !ok {
			return nil
		}
		cur = next
	}
	return cur
}

func Forfeit(wk Window, now int64) float64 {
	wkLeft := rb.RoundToInt(math.Max(100.0-wk.Used, 0))
	daysToReset := math.Max(float64(wk.Reset-now)/86400.0, 0)
	return float64(wkLeft) - daysToReset*(100.0/7.0)
}

func BurnDown(wk Window, now int64) bool {
	return Forfeit(wk, now) >= env.Float("CCPOOL_CHECK_BURNDOWN_FORFEIT", 15)
}
