package status

import (
	"strconv"

	"github.com/SeanLF/ccpool/internal/burn"
	"github.com/SeanLF/ccpool/internal/calib"
	"github.com/SeanLF/ccpool/internal/fmtx"
	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/profile"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/report"
	"github.com/SeanLF/ccpool/internal/runway"
	"github.com/SeanLF/ccpool/internal/settings"
	"github.com/SeanLF/ccpool/internal/store"
)

func Status(now int64) []string {
	s, sSt := store.Open()
	if s != nil {
		defer s.Close()
	}

	wk, ok := report.ResolveWeekly(s, now)
	if !ok {

		if sSt != store.StateOK {
			return []string{absentOrCorrupt(sSt)}
		}

		if nudge, ok := recoveryNudgeFull(); ok {
			return nudge
		}
		return []string{
			"weekly pool: no data yet. Wire `ccpool statusline` as your Claude Code",
			"statusLine command (settings.json) so it can capture rate_limits, then use CC once.",
		}
	}

	used := wk.Used
	dpp, dppOK := calib.DollarPerPct(s, now, false)
	dollars := "  ·  ($ value calibrating -- needs ccusage + a few days of history)"
	if dppOK {
		dollars = "  ·  ~" + report.USD((100-used)*dpp) + " left of ~" + report.USD(100*dpp) + " (API-equiv)"
	}

	lines := []string{
		"Weekly pool  ·  " + strconv.Itoa(rb.RoundToInt(used)) + "% used" + dollars +
			"  ·  resets " + report.At(wk.Reset) + " (" + fmtx.Dur(wk.Reset-now) + ")" + wk.Stamp(),
		"Pace         ·  " + report.PacePhrase(pool.GetPace(profile.Load(), used, wk.Reset, now)),
	}

	var pr burn.Projection
	hasPr := false
	if sSt == store.StateOK {
		if wkHist, st := burn.WeeklyEnvelope(s, now); st == store.StateOK {
			pr, hasPr = burn.Project(wkHist)
		}
	}
	if hasPr {

		capH := (100.0 - used) / pr.BurnPerH
		dcap := capH / 24.0
		dreset := float64(wk.Reset-now) / 86400.0
		verdict := "resets first (in " + rb.Fmt1(dreset) + "d) -- you're clear"
		if capH*3600 < float64(wk.Reset-now) {
			verdict = "⚠ ~" + rb.Fmt1(dreset-dcap) + "d BEFORE reset -- you'll throttle early"
		}
		lines = append(lines, "Burn         ·  ~"+rb.Fmt1(pr.BurnPerH)+"%/h -> hits cap in ~"+rb.Fmt1(dcap)+"d; "+verdict)

		if r, ok := runway.Estimate(used, wk.Reset, pr, hasPr, now); ok {
			lines = append(lines, "Runway       ·  "+runway.Phrase(r, wk.Reset-now))
		}
	}

	if g, ok := cutoverGuard(s); ok {
		lines = append(lines, g)
	}

	snaps := store.LoadSnapshots(s)
	if fh, ok := pool.GetWindow(snaps, "five_hour", now, 6*3600); ok {
		age, _ := pool.DataAge(snaps, now)
		if age <= settings.Stale() && fh.Used >= 70 {
			lines = append(lines, "5h window    ·  "+strconv.Itoa(rb.RoundToInt(fh.Used))+
				"% used (resets "+fmtx.Dur(fh.Reset-now)+") -- session throttle near")
		}
	}

	if nudge, ok := recoveryNudgeFull(); ok {
		lines = append(append(nudge, ""), lines...)
	}
	return lines
}
