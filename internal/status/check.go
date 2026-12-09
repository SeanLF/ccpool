package status

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/SeanLF/ccpool/internal/burn"
	"github.com/SeanLF/ccpool/internal/clock"
	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/fmtx"
	"github.com/SeanLF/ccpool/internal/paths"
	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/runway"
	"github.com/SeanLF/ccpool/internal/settings"
	"github.com/SeanLF/ccpool/internal/store"
)

func Report(now int64) (lines []string, code int) {
	defer func() {
		if r := recover(); r != nil {
			lines = []string{fmt.Sprintf("ccpool check: %v", r)}
			code = 2
		}
	}()

	s, sSt := store.Open()
	if s != nil {
		defer s.Close()
	}
	snaps, snapSt := readSnapshots(s, sSt)
	if len(snaps) == 0 {

		if line, ok := recoveryNudgeBrief(); ok {
			return []string{line}, 2
		}
		return []string{absentOrCorrupt(snapSt)}, 2
	}

	age, ageOK := pool.DataAge(snaps, now)
	ses, sesOK := pool.GetWindow(snaps, "five_hour", now, 6*3600)

	sesReported := sesOK || pool.Reported(snaps, "five_hour", 6*3600)
	wk, wkOK := pool.GetWindow(snaps, "seven_day", now, pool.Week+86400)

	var wkHist, sesHist []burn.Entry
	histState := sSt
	if sSt == store.StateOK {
		var wkSt, sesSt store.ReadState
		wkHist, wkSt = weeklyEnvelope(s, now)
		if sesReported {
			sesHist, sesSt = fiveHourEnvelope(s, now)
		}
		histState = worseState(wkSt, sesSt)
	}

	t := time.Unix(now, 0).Local()
	out := []string{
		"time     " + t.Format("2006-01-02") + " " + clock.Time(t) + " " + t.Format("MST (Mon)"),
		"data     " + freshness(age, ageOK),
		"",
	}
	if g, ok := cutoverGuard(s); ok {
		out = append(out, g, "")
	}
	sesSoon := sessionLines(&out, ses, sesOK, sesReported, sesHist, now)
	paceWarn := weeklyLines(&out, wk, wkOK, wkHist, histState, now)
	out = append(out, "")
	out = append(out, "VERDICT  "+verdict(ses, sesOK, sesReported, wk, wkOK, sesSoon, paceWarn, now))
	if line, ok := recoveryNudgeBrief(); ok {
		out = append([]string{line, ""}, out...)
	}
	return out, 0
}

func readSnapshots(s *store.Store, sSt store.ReadState) ([]map[string]any, store.ReadState) {
	if s == nil || sSt != store.StateOK {
		return nil, sSt
	}
	return s.Snapshots()
}

func recoveryNudgeFull() ([]string, bool) {
	rows, pending := store.RecoveryPending()
	if !pending {
		return nil, false
	}
	defer store.ClearRecoveryMark()
	var head string
	switch {
	case rows > 0:
		head = "recovered ·  the usage database was corrupted and rebuilt; " + strconv.Itoa(rows) + " history rows restored from the last backup."
	case rows < 0:
		head = "recovered ·  the usage database was corrupted and rebuilt; a backup existed but could not be read."
	default:
		head = "recovered ·  the usage database was corrupted and rebuilt; no backup was available to restore history."
	}
	lines := []string{head}
	if q := latestQuarantine(); q != "" {
		scratch := paths.DB() + ".salvage.db"
		lines = append(lines,
			"             the corrupt copy is kept at "+q,
			"             salvage it into a scratch db to inspect:  sqlite3 "+q+" .recover | sqlite3 "+scratch)
	}
	return lines, true
}

func recoveryNudgeBrief() (string, bool) {
	if _, pending := store.RecoveryPending(); !pending {
		return "", false
	}
	return "recovered ·  the usage database was corrupted and rebuilt -- run `ccpool status` for details.", true
}

func latestQuarantine() string {
	matches, _ := filepath.Glob(paths.DB() + ".corrupt-*")
	newest, newestT := "", int64(-1)
	for _, m := range matches {
		if fi, err := os.Stat(m); err == nil && fi.ModTime().Unix() > newestT {
			newest, newestT = m, fi.ModTime().Unix()
		}
	}
	return newest
}

func absentOrCorrupt(st store.ReadState) string {
	switch st {
	case store.StateTransient:
		return "The usage database is busy or out of reach, so the budget is unknown. Do not guess it.\n" +
			"Run this again in a moment."
	case store.StateCorrupt:
		return "The usage database is corrupt, so the budget is unknown. Do not guess it. The next\n" +
			"statusline update rebuilds it: run this again after a Claude Code window redraws."
	default:
		return "No usage updates yet. The statusline records one each time a Claude Code window draws it,\n" +
			"and a background job with no window does not. Open or refresh a Claude Code window, then run\n" +
			"this again. Do not guess the budget."
	}
}

func cutoverGuard(s *store.Store) (string, bool) {
	if s == nil {
		return "", false
	}
	last, st := s.LastSessionRow(nil)
	if st != store.StateOK || last != nil {
		return "", false
	}
	if fi, err := os.Stat(paths.History()); err == nil && fi.Size() > 0 {
		return "history  ·  " + paths.History() + " has rows but the database is empty --\n" +
			"         run the one-off importer to restore the weekly rate and runway", true
	}
	return "", false
}

func worseState(a, b store.ReadState) store.ReadState {
	if a == store.StateCorrupt || b == store.StateCorrupt {
		return store.StateCorrupt
	}
	if a == store.StateTransient || b == store.StateTransient {
		return store.StateTransient
	}
	return store.StateOK
}

func freshness(age int64, ageOK bool) string {
	if !ageOK {
		return "unknown age"
	}
	if age <= 90 {
		return "fresh (" + strconv.FormatInt(age, 10) + "s ago)"
	}
	if age <= env.Int64("CCPOOL_CHECK_STALE_SECS", 900) {
		return fmtx.Dur(age) + " old"
	}
	return "STALE -- " + fmtx.Dur(age) + " old. The statusline does not update, so the budget can be different now."
}

func sessionLines(lines *[]string, ses pool.Window, sesOK, sesReported bool, sesHist []burn.Entry, now int64) bool {
	if !sesReported {
		return false
	}
	if !sesOK {
		*lines = append(*lines, "SESSION  (no current 5h window: every update is from before the last reset)")
		return false
	}
	*lines = append(*lines, fmt.Sprintf("SESSION  %d%% used  ·  resets in %s  (5h window)", rb.RoundToInt(ses.Used), fmtx.Dur(ses.Reset-now)))

	sp, ok := burn.ProjectRecent(sesHist, now, "ses")
	if !ok {
		return false
	}
	capIn := sp.HoursToCap * 3600
	rate := fmt.Sprintf("%.1f%% an hour", sp.RatePerH)
	if sp.RatePerH >= 60 {
		rate = fmt.Sprintf("%.1f%% a minute", sp.RatePerH/60.0)
	}
	if float64(ses.Reset-now) <= capIn {
		*lines = append(*lines, fmt.Sprintf("         rate: ~%s. The window resets in %s, before the limit.", rate, fmtx.Dur(ses.Reset-now)))
		return false
	}
	*lines = append(*lines, fmt.Sprintf("         rate: ~%s. You reach the 5h limit in ~%s.", rate, fmtx.Dur(int64(capIn))))
	return capIn <= float64(env.Int64("CCPOOL_CHECK_SES_SOON_SECS", 900))
}

func weeklyLines(lines *[]string, wk pool.Window, wkOK bool, wkHist []burn.Entry, histState store.ReadState, now int64) bool {
	if !wkOK {
		*lines = append(*lines, "WEEKLY   (no current 7d window: updates are missing or out of date)")
		return false
	}
	used, reset := wk.Used, wk.Reset
	*lines = append(*lines, fmt.Sprintf("WEEKLY   %d%% used  ·  resets in %s  (7d window)", rb.RoundToInt(used), fmtx.Dur(reset-now)))

	prof := settings.Profile()
	p := pool.GetPace(prof, used, reset, now)
	paceWarn := settings.Rules().PaceWarn(p)
	daysLeft := math.Max(float64(reset-now)/86400.0, 0.0001)
	remaining := math.Max(100.0-used, 0.0)
	todayCap := clampF(math.Min(remaining, remaining/daysLeft), 0, 100)
	frame := "24/7"
	if !prof.Uniform() {
		frame = "in your work hours"
	}

	var note string
	switch {
	case math.Abs(p.Delta) < 2:
		note = "You are on pace"
	case p.Delta > 0:
		note = fmt.Sprintf("You are %d points ahead", rb.RoundToInt(p.Delta))
	default:
		note = fmt.Sprintf("You are %d points under", rb.RoundToInt(-p.Delta))
	}
	*lines = append(*lines, fmt.Sprintf("         pace: %d%% now, %s. %s.", rb.RoundToInt(p.ElapsedPct), frame, note))
	*lines = append(*lines, fmt.Sprintf("         to use the rest evenly: ~%d%% a day until the reset", rb.RoundToInt(todayCap)))

	proj, hasProj := burn.Project(wkHist)
	if hasProj {
		secsToCap := proj.HoursToCap * 3600
		if secsToCap >= float64(reset-now) {
			*lines = append(*lines, fmt.Sprintf("         rate: ~%.1f%% an hour. Non-stop at this rate, the pool lasts until the reset.", proj.BurnPerH))
		} else {
			idle := float64(reset-now) - secsToCap
			tail := "just before the reset"
			if idle > env.Float("CCPOOL_CHECK_IDLE_WARN_H", 24)*3600 {
				tail = fmtx.Dur(int64(idle)) + " before the reset"
			}
			*lines = append(*lines, fmt.Sprintf("         rate: ~%.1f%% an hour. Non-stop at this rate, you reach the limit in ~%s, %s.", proj.BurnPerH, fmtx.Dur(int64(secsToCap)), tail))
		}
	} else {
		switch histState {
		case store.StateCorrupt:
			*lines = append(*lines, "         rate: the history is unreadable, so there is no estimate")
		case store.StateTransient:
			*lines = append(*lines, "         rate: could not read the history. Run this again.")
		}
	}
	if r, ok := runway.Estimate(settings.Runway(), prof, used, reset, proj, hasProj, now); ok {
		*lines = append(*lines, "         runway: "+runway.Phrase(r, reset-now))
	}
	return paceWarn
}

func verdict(ses pool.Window, sesOK, sesReported bool, wk pool.Window, wkOK bool, sesSoon, paceWarn bool, now int64) string {
	sessionFull := env.Float("CCPOOL_CHECK_SES_FULL", 92)
	weeklyLow := env.Float("CCPOOL_CHECK_WEEKLY_LOW", 90)
	rules := settings.Rules()

	wkLeft := 0
	if wkOK {
		wkLeft = rb.RoundToInt(math.Max(100.0-wk.Used, 0))
	}

	switch {
	case sesOK && (ses.Used >= sessionFull || sesSoon) && (!wkOK || wk.Used < weeklyLow):
		left := "The weekly pool is unknown, so check again after the reset."
		if wkOK {
			left = strconv.Itoa(wkLeft) + "% of the weekly pool is left, so do not stop for good."
		}
		state := "you reach the 5h limit soon"
		if ses.Used >= sessionFull {
			state = "the 5h window is almost full"
		}
		return "SESSION-LIMITED -- " + state + " and resets in " + fmtx.Dur(ses.Reset-now) + ". Finish the current step, then pause until the reset. " +
			left
	case wkOK && wk.Used >= weeklyLow && (wk.Reset-now) <= rules.Coast:
		return "COAST -- " + strconv.Itoa(wkLeft) + "% of the weekly pool is left and resets in " + fmtx.Dur(wk.Reset-now) + ". Use it."
	case wkOK && wk.Used >= weeklyLow:
		return "WIND DOWN -- " + strconv.Itoa(wkLeft) + "% of the weekly pool is left and resets in " + fmtx.Dur(wk.Reset-now) + ". Finish the current step, commit, and stop. Do not write handover documents."
	case wkOK && wk.Used < weeklyLow && rules.BurnDown(wk, now):
		lost := rb.RoundToInt(pool.Forfeit(wk, now))
		return "BURN DOWN -- " + strconv.Itoa(wkLeft) + "% of the weekly pool is left and resets in " + fmtx.Dur(wk.Reset-now) + ". At this rate, ~" + strconv.Itoa(lost) +
			"% is not used before the reset. Use it on work that can wait."
	case !wkOK && !sesOK:
		return "UNKNOWN -- no current budget data. Open a Claude Code window so the statusline updates. Do not guess."
	case paceWarn:
		head := "You are ahead of pace"
		if wkOK {
			head = strconv.Itoa(wkLeft) + "% of the weekly pool is left and you are ahead of pace"
		}
		return "PACE DOWN -- " + head + ". Finish the current task before you start a large new one."
	default:

		wkp := "the weekly pool is unknown (open Claude Code to update it)"
		if wkOK {
			wkp = strconv.Itoa(wkLeft) + "% of the weekly pool is left"
		}
		sesp := " and the session is unknown"
		switch {
		case sesOK:
			sesp = " and the session has room"
		case !sesReported:
			sesp = ""
		}
		return "KEEP GOING -- " + wkp + sesp + "."
	}
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
