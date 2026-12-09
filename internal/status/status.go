package status

import (
	"strconv"

	"github.com/SeanLF/ccpool/internal/burn"
	"github.com/SeanLF/ccpool/internal/calib"
	"github.com/SeanLF/ccpool/internal/fmtx"
	"github.com/SeanLF/ccpool/internal/pool"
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
			"No weekly pool data yet. Run `ccpool init --apply`, then use Claude Code once.",
		}
	}

	used := wk.Used
	prof := settings.Profile()
	dpp, dppOK := calib.DollarPerPct(s, now, false)
	dollars := "  ·  $ value needs ccusage and a few days of history"
	if dppOK {
		dollars = "  ·  ~" + report.USD((100-used)*dpp) + " of ~" + report.USD(100*dpp) + " left at API prices"
	}

	lines := []string{
		"Weekly pool  ·  " + strconv.Itoa(rb.RoundToInt(used)) + "% used" + dollars +
			"  ·  resets " + report.At(wk.Reset) + ", in " + fmtx.Dur(wk.Reset-now) + wk.Stamp(),
		"Pace         ·  " + report.PacePhrase(pool.GetPace(prof, used, wk.Reset, now), prof),
	}

	var pr burn.Projection
	hasPr := false
	if sSt == store.StateOK {
		if wkHist, st := weeklyEnvelope(s, now); st == store.StateOK {
			pr, hasPr = burn.Project(wkHist)
		}
	}
	if hasPr {

		capH := (100.0 - used) / pr.BurnPerH
		dcap := capH / 24.0
		dreset := float64(wk.Reset-now) / 86400.0
		rate := "Rate         ·  ~" + rb.Fmt1(pr.BurnPerH) + "% an hour. Non-stop at this rate, "
		if capH*3600 < float64(wk.Reset-now) {
			rate = "Rate         ·  ⚠ ~" + rb.Fmt1(pr.BurnPerH) + "% an hour. Non-stop at this rate, you reach the limit in ~" +
				rb.Fmt1(dcap) + "d, " + rb.Fmt1(dreset-dcap) + "d before the reset."
		} else {
			rate += "the pool lasts until the reset."
		}
		lines = append(lines, rate)

		if r, ok := runway.Estimate(settings.Runway(), prof, used, wk.Reset, pr, hasPr, now); ok {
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
				"% used, resets in "+fmtx.Dur(fh.Reset-now)+". The session limit is near.")
		}
	}

	if nudge, ok := recoveryNudgeFull(); ok {
		lines = append(append(nudge, ""), lines...)
	}
	return lines
}
