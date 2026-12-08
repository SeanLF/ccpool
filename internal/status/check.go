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
		return "Usage data is temporarily unreadable -- the database is busy or unreachable. Treat budget as\n" +
			"unknown; don't guess. This is usually transient; re-run in a moment."
	case store.StateCorrupt:
		return "The usage database is unreadable (corrupt). Treat budget as unknown; don't guess. A fresh\n" +
			"statusline render rebuilds it; re-run once an interactive window has redrawn."
	default:
		return "No usage snapshots yet. The statusline writes one per session on every render, so this is\n" +
			"empty only if no interactive Claude Code window has drawn on this machine recently (e.g. a\n" +
			"pure background job with no TUI). Open/refresh an interactive window, then re-run. Don't guess."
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
			"         run the one-off importer to restore weekly burn/runway", true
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
	return "STALE -- " + fmtx.Dur(age) + " old; the statusline isn't rendering, so the budget may have moved."
}

func sessionLines(lines *[]string, ses pool.Window, sesOK, sesReported bool, sesHist []burn.Entry, now int64) bool {
	if !sesReported {
		return false
	}
	if !sesOK {
		*lines = append(*lines, "SESSION  (no live 5h window across sessions -- all snapshots predate the last reset)")
		return false
	}
	*lines = append(*lines, fmt.Sprintf("SESSION  %d%% used  ·  resets in %s  (5h window)", rb.RoundToInt(ses.Used), fmtx.Dur(ses.Reset-now)))

	sp, ok := burn.ProjectRecent(sesHist, now, "ses")
	if !ok {
		return false
	}
	capIn := sp.HoursToCap * 3600
	rate := fmt.Sprintf("%.1f%%/h", sp.RatePerH)
	if sp.RatePerH >= 60 {
		rate = fmt.Sprintf("%.1f%%/min", sp.RatePerH/60.0)
	}
	if float64(ses.Reset-now) <= capIn {
		*lines = append(*lines, fmt.Sprintf("         burn: ~%s, the window resets first (in %s)", rate, fmtx.Dur(ses.Reset-now)))
		return false
	}
	*lines = append(*lines, fmt.Sprintf("         burn: ~%s hits the 5h cap in ~%s", rate, fmtx.Dur(int64(capIn))))
	return capIn <= float64(env.Int64("CCPOOL_CHECK_SES_SOON_SECS", 900))
}

func weeklyLines(lines *[]string, wk pool.Window, wkOK bool, wkHist []burn.Entry, histState store.ReadState, now int64) bool {
	if !wkOK {
		*lines = append(*lines, "WEEKLY   (no live 7d window across sessions -- snapshots missing or stale)")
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
	even := prof.Uniform()
	word := "your work-rhythm pace"
	if even {
		word = "even-burn pace"
	}

	var note string
	switch {
	case math.Abs(p.Delta) < 2:
		note = "on " + word
	case p.Delta > 0:
		note = fmt.Sprintf("%d points ahead of %s", rb.RoundToInt(p.Delta), word)
	default:
		note = fmt.Sprintf("%d points under %s", rb.RoundToInt(-p.Delta), word)
	}
	label := "of " + word
	if even {
		label = "of week elapsed"
	}
	*lines = append(*lines, fmt.Sprintf("         %d%% %s, %s", rb.RoundToInt(p.ElapsedPct), label, note))
	*lines = append(*lines, fmt.Sprintf("         even spend: ~%d%%/day to reset", rb.RoundToInt(todayCap)))

	proj, hasProj := burn.Project(wkHist)
	if hasProj {
		secsToCap := proj.HoursToCap * 3600
		if secsToCap >= float64(reset-now) {
			*lines = append(*lines, fmt.Sprintf("         burn: ~%.1f%%/h non-stop stays under the cap", proj.BurnPerH))
		} else {
			idle := float64(reset-now) - secsToCap
			tail := "just before reset"
			if idle > env.Float("CCPOOL_CHECK_IDLE_WARN_H", 24)*3600 {
				tail = fmtx.Dur(int64(idle)) + " before reset"
			}
			*lines = append(*lines, fmt.Sprintf("         burn: ~%.1f%%/h non-stop hits the cap in ~%s, %s", proj.BurnPerH, fmtx.Dur(int64(secsToCap)), tail))
		}
	} else {
		switch histState {
		case store.StateCorrupt:
			*lines = append(*lines, "         burn: history unreadable, no projection")
		case store.StateTransient:
			*lines = append(*lines, "         burn: history read failed, retry")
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
		left := "budget"
		if wkOK {
			left = strconv.Itoa(wkLeft) + "%"
		}
		state := "5h cap soon"
		if ses.Used >= sessionFull {
			state = "5h window almost full"
		}
		return "SESSION-LIMITED -- " + state + ", resets in " + fmtx.Dur(ses.Reset-now) + ". Land in-flight work, pause, resume after; " +
			left + " weekly left, so not done."
	case wkOK && wk.Used >= weeklyLow && (wk.Reset-now) <= rules.Coast:
		return "COAST -- " + strconv.Itoa(wkLeft) + "% weekly left, resets in " + fmtx.Dur(wk.Reset-now) + ". Spend it."
	case wkOK && wk.Used >= weeklyLow:
		return "WIND DOWN -- " + strconv.Itoa(wkLeft) + "% weekly left, resets in " + fmtx.Dur(wk.Reset-now) + ". Land in-flight work, commit, stop. No handover docs."
	case wkOK && wk.Used < weeklyLow && rules.BurnDown(wk, now):
		lost := rb.RoundToInt(pool.Forfeit(wk, now))
		return "BURN DOWN -- " + strconv.Itoa(wkLeft) + "% weekly left, resets in " + fmtx.Dur(wk.Reset-now) + "; ~" + strconv.Itoa(lost) +
			"% goes unspent at this pace. Spend it on deferrable work."
	case !wkOK && !sesOK:
		return "UNKNOWN -- no live budget data. Re-render the statusline; don't guess."
	case paceWarn:
		head := "ahead of pace"
		if wkOK {
			head = strconv.Itoa(wkLeft) + "% weekly left, ahead of pace"
		}
		return "PACE DOWN -- " + head + ". Finish what's in flight before a big new thread."
	default:

		wkp := "weekly unknown, re-render"
		if wkOK {
			wkp = strconv.Itoa(wkLeft) + "% weekly left"
		}
		sesp := ", session unknown"
		switch {
		case sesOK:
			sesp = ", session has room"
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
