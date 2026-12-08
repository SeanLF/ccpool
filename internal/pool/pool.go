// Package pool reconciles the account-global rate_limits % across the per-session statusline
// snapshots — the one thing ccusage can't see. Each snapshot is frozen at a session's last API
// turn, so a window is reconciled across sessions: newest still-plausible reset, max used% on it.
package pool

import (
	"math"

	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/profile"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/store"
)

// Week is the 7-day weekly window length in seconds.
const Week = 7 * 86400

// resetJitter is how far below the newest reset a snapshot's reset may sit and still count as the
// SAME window. Snapshots freeze resets_at at different render moments, so Anthropic's reported epoch
// wobbles a few seconds between them; a strict max otherwise picks a lone outlier snapshot and
// under-reports used%. A window is >= 5h from its neighbour, so 300s can't merge two real windows.
const resetJitter = 300

// Stale is how old a snapshot may be before the raw % is distrusted (CCPOOL_STALE_SECS, default
// 120s). During active use the statusline re-renders seconds apart, so a trustworthy snapshot is
// seconds old; past this the caller extrapolates or tiers down.
func Stale() int64 {
	return env.Int64("CCPOOL_STALE_SECS", 120)
}

// Window is a reconciled rate-limit window: the used % and its reset epoch.
type Window struct {
	Used  float64
	Reset int64
}

// LoadSnapshots reads every per-session snapshot from the already-open store, each parsed to a map
// (store.Snapshots drops unparseable rows). FAILS OPEN: a nil store (open failed) or a non-OK read
// yields an empty slice, so the hot-path callers (warn) degrade to "no data" and never panic. Callers
// reduce over the whole set (max used%, newest reset/captured_at, or a session match) -> order-free.
// The store handle is threaded in so one command invocation opens the DB once, not once per read.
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

// GetWindow reconciles one account-global window across snapshots frozen at differing staleness:
// the newest still-plausible reset, and the MAX used% on it (monotonic within a window -> freshest).
// Guards the leak bug (#52326: used% carrying a resets_at epoch) and clamps garbage. ok=false when
// no plausible window exists.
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
	// Newest plausible reset, then the max used% on it (monotonic within a window -> freshest).
	// Bucket resets within resetJitter of the max so the wobbling epoch stays one window; used% is
	// clamped to [0,100] above and maxReset is one of lives', so a 0.0 seed is safe.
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

// DataAge is the seconds since the freshest snapshot across all sessions. ok=false if none.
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

// Pace measures used% against the fraction of the window's ACTIVITY WEIGHT elapsed (Profile). With
// the default even profile that is the plain elapsed fraction. delta>0 = ahead of pace.
type Pace struct {
	ElapsedPct float64
	Delta      float64
	ToReset    int64
}

func GetPace(used float64, reset, now int64) Pace {
	pct := profile.Load().ElapsedFraction(reset-Week, now, reset) * 100
	return Pace{ElapsedPct: pct, Delta: used - pct, ToReset: reset - now}
}

// Weekly / FiveHour reconcile the two windows with their age attached (age via the caller).
func Weekly(snaps []map[string]any, now int64) (Window, bool) {
	return GetWindow(snaps, "seven_day", now, Week+86400)
}

func FiveHour(snaps []map[string]any, now int64) (Window, bool) {
	return GetWindow(snaps, "five_hour", now, 6*3600)
}

// Reported says whether any snapshot captured within `within` seconds of the newest one carrying
// rate_limits has the window at all. Separates "the account reports no such window" (ultra has no 5h limit) from "it
// expired". Anchored on the newest snapshot, not now: old snapshots persist for months so only recent
// ones speak for the plan, but a long idle stretch mustn't make a Max plan look like ultra. A new
// session renders before its first API response with no rate_limits, so it can't be the anchor.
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

// --- helpers ---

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

// Forfeit is the unspent-at-reset headroom: at the even ~1/7-per-day pace, how much of the weekly
// pool left would still be on the table when the week resets. Shared so check and the statusline
// apply one rule.
func Forfeit(wk Window, now int64) float64 {
	wkLeft := rb.RoundToInt(math.Max(100.0-wk.Used, 0))
	daysToReset := math.Max(float64(wk.Reset-now)/86400.0, 0)
	return float64(wkLeft) - daysToReset*(100.0/7.0)
}

// BurnDown fires when a meaningful chunk would go unspent -> nudge to spend it.
func BurnDown(wk Window, now int64) bool {
	return Forfeit(wk, now) >= env.Float("CCPOOL_CHECK_BURNDOWN_FORFEIT", 15)
}
