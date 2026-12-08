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
	"github.com/SeanLF/ccpool/internal/profile"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/runway"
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
		wkHist, wkSt = burn.WeeklyEnvelope(s, now)
		if sesReported {
			sesHist, sesSt = burn.FiveHourEnvelope(s, now)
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
	return "STALE -- " + fmtx.Dur(age) + " old; statusline not rendering. The real budget may have moved."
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
		*lines = append(*lines, fmt.Sprintf("         burn: ~%s -> window resets (in %s) before you'd cap, fine", rate, fmtx.Dur(ses.Reset-now)))
		return false
	}
	*lines = append(*lines, fmt.Sprintf("         burn: ~%s -> 5h cap in ~%s at this rate; land work before the pause", rate, fmtx.Dur(int64(capIn))))
	return capIn <= float64(env.Int64("CCPOOL_CHECK_SES_SOON_SECS", 900))
}

func weeklyLines(lines *[]string, wk pool.Window, wkOK bool, wkHist []burn.Entry, histState store.ReadState, now int64) bool {
	if !wkOK {
		*lines = append(*lines, "WEEKLY   (no live 7d window across sessions -- snapshots missing or stale)")
		return false
	}
	used, reset := wk.Used, wk.Reset
	*lines = append(*lines, fmt.Sprintf("WEEKLY   %d%% used  ·  resets in %s  (7d window)", rb.RoundToInt(used), fmtx.Dur(reset-now)))

	p := pool.GetPace(used, reset, now)
	paceWarn := p.Delta > env.Float("CCPOOL_PACE_MARGIN", 3) && p.ToReset > env.Int64("CCPOOL_COAST_SECS", 43200)
	daysLeft := math.Max(float64(reset-now)/86400.0, 0.0001)
	remaining := math.Max(100.0-used, 0.0)
	todayCap := clampF(math.Min(remaining, remaining/daysLeft), 0, 100)
	even := profile.Load().Uniform()
	word := "your work-rhythm pace"
	if even {
		word = "even-burn pace"
	}

	var note string
	switch {
	case math.Abs(p.Delta) < 2:
		note = "on " + word
	case p.Delta > 0:
		note = fmt.Sprintf("%dpts AHEAD of %s (burning fast)", rb.RoundToInt(p.Delta), word)
	default:

		tail := ""
		if even {
			tail = " -- expected unless you run 24/7 (idle/sleep counts as elapsed)"
		}
		note = fmt.Sprintf("%dpts UNDER %s%s", rb.RoundToInt(-p.Delta), word, tail)
	}
	label := "of " + word
	if even {
		label = "of week elapsed"
	}
	*lines = append(*lines, fmt.Sprintf("         %d%% %s -> %s", rb.RoundToInt(p.ElapsedPct), label, note))
	*lines = append(*lines, fmt.Sprintf("         pace guide: ~%d%%/day spends the rest evenly to reset (not a hard cap)", rb.RoundToInt(todayCap)))

	proj, hasProj := burn.Project(wkHist)
	if hasProj {
		secsToCap := proj.HoursToCap * 3600
		if secsToCap >= float64(reset-now) {
			*lines = append(*lines, fmt.Sprintf("         burn: ~%.1f%%/h -> even non-stop, resets before you'd reach the cap, fine", proj.BurnPerH))
		} else {
			idle := float64(reset-now) - secsToCap
			tail := "just shy of reset -> burn it down freely"
			if idle > env.Float("CCPOOL_CHECK_IDLE_WARN_H", 24)*3600 {
				tail = "~" + fmtx.Dur(int64(idle)) + " idle before reset -- ease off IF you'll sustain this unattended"
			}
			*lines = append(*lines, fmt.Sprintf("         burn: ~%.1f%%/h; IF sustained 24/7, cap in ~%s -- %s (idle/sleep stretches this out)", proj.BurnPerH, fmtx.Dur(int64(secsToCap)), tail))
		}
	} else {
		switch histState {
		case store.StateCorrupt:
			*lines = append(*lines, "         burn: history unreadable -- projection unavailable (not a clear signal)")
		case store.StateTransient:
			*lines = append(*lines, "         burn: history read failed -- projection unknown, retry (a busy or unreachable database)")
		}
	}
	if r, ok := runway.Estimate(used, reset, proj, hasProj, now); ok {
		*lines = append(*lines, "         runway: "+runway.Phrase(r, reset-now))
	}
	return paceWarn
}

func verdict(ses pool.Window, sesOK, sesReported bool, wk pool.Window, wkOK bool, sesSoon, paceWarn bool, now int64) string {
	sessionFull := env.Float("CCPOOL_CHECK_SES_FULL", 92)
	weeklyLow := env.Float("CCPOOL_CHECK_WEEKLY_LOW", 90)
	coast := env.Int64("CCPOOL_COAST_SECS", 43200)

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
		rst := " (resets in " + fmtx.Dur(ses.Reset-now) + ")"
		state := "on pace to hit the 5h cap soon at your current burn"
		if ses.Used >= sessionFull {
			state = "5h window almost full"
		}
		return "SESSION-LIMITED -- " + state + rst + ". TEMPORARY: land in-flight work, then pause and resume after " +
			"the session resets. Do NOT call the work done while " + left + " of the weekly pool remains."
	case wkOK && wk.Used >= weeklyLow && (wk.Reset-now) <= coast:
		return "COAST -- weekly is nearly spent (" + strconv.Itoa(wkLeft) + "% left) but it resets in " + fmtx.Dur(wk.Reset-now) + ". " +
			"Unspent budget is use-it-or-lose-it, so spend the rest freely."
	case wkOK && wk.Used >= weeklyLow:
		return "WIND DOWN -- weekly pool is nearly spent (" + strconv.Itoa(wkLeft) + "% left). Land what's in flight, commit, and stop for the " +
			"week. Write no docs or handover notes."
	case wkOK && wk.Used < weeklyLow && pool.BurnDown(wk, now):
		lost := rb.RoundToInt(pool.Forfeit(wk, now))
		return "BURN DOWN -- " + strconv.Itoa(wkLeft) + "% unspent, reset in " + fmtx.Dur(wk.Reset-now) + "; at your ~1/7/day pace ~" + strconv.Itoa(lost) + "% " +
			"would go UNSPENT and reset to zero (you can't bank it). If you have valuable but deferrable work -- deep " +
			"passes, parallel fan-outs, research, an overnight loop -- spend it now: go bigger/parallel. Not busywork, " +
			"but don't waste the headroom."
	case !wkOK && !sesOK:
		return "UNKNOWN -- no live budget data across snapshots. Don't guess; re-render the statusline."
	case paceWarn:
		head := "weekly headroom"
		if wkOK {
			head = strconv.Itoa(wkLeft) + "% weekly headroom"
		}
		return "PACE DOWN -- " + head + ", but you're past the linear share of the week. Front-loaded, not doomed -- it " +
			"self-corrects for interactive work. Before a big new thread, spread the spend; finish or checkpoint " +
			"what's in flight first."
	default:

		wkp := "weekly unknown (no live window -- re-render)"
		if wkOK {
			wkp = strconv.Itoa(wkLeft) + "% weekly headroom"
		}
		sesp := ", session unknown (no live window)"
		switch {
		case sesOK:
			sesp = ", session has room"
		case !sesReported:
			sesp = ""
		}
		return "KEEP GOING -- " + wkp + sesp + ". Spend the budget you were asked to spend."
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
