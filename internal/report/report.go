package report

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/SeanLF/ccpool/internal/profile"

	"github.com/SeanLF/ccpool/internal/calib"
	"github.com/SeanLF/ccpool/internal/clock"
	"github.com/SeanLF/ccpool/internal/fmtx"
	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/settings"
	"github.com/SeanLF/ccpool/internal/store"
)

type Confidence int

const (
	Fresh Confidence = iota
	Estimated
	Stale
)

type Weekly struct {
	Used       float64
	Reset      int64
	Age        int64
	Confidence Confidence
}

func ResolveWeekly(s *store.Store, now int64) (Weekly, bool) {
	snaps := store.LoadSnapshots(s)
	w, ok := pool.GetWindow(snaps, "seven_day", now, pool.Week+86400)
	if !ok {
		return Weekly{}, false
	}
	age, _ := pool.DataAge(snaps, now)
	res := Weekly{Used: w.Used, Reset: w.Reset, Age: age, Confidence: Fresh}
	if age <= settings.Stale() {
		return res, true
	}

	if dpp, ok := calib.DollarPerPct(s, now, false); ok {
		if accrued, ok := calib.CostSince(s, now-age, now, now); ok && accrued >= 0 {
			res.Used = clamp(w.Used+accrued/dpp, 0, 100)
			res.Confidence = Estimated
			return res, true
		}
	}
	res.Confidence = Stale
	return res, true
}

func (w Weekly) Stamp() string {
	switch w.Confidence {
	case Estimated:
		return "  ·  estimated: last update " + fmtx.Dur(w.Age) + " ago, plus cost since"
	case Stale:
		return "  ·  ⚠ last update " + fmtx.Dur(w.Age) + " ago, can be out of date. Open Claude Code to update it."
	default:
		if w.Age > 300 {
			return fmt.Sprintf("  ·  updated %dm ago", w.Age/60)
		}
		return ""
	}
}

func PacePhrase(p pool.Pace, prof profile.Config) string {
	rules := settings.Rules()
	if rules.Coasting(p) {
		return "resets in " + fmtx.Dur(p.ToReset) + ". What you do not use is lost, so use it."
	}
	frame := fmt.Sprintf("pace is %d%% now, 24/7", rb.RoundToInt(p.ElapsedPct))
	if prof.Scheduled() {
		frame = fmt.Sprintf("pace is %d%% now, in your work hours", rb.RoundToInt(p.ElapsedPct))
	}
	switch {
	case rules.Ahead(p):
		return fmt.Sprintf("%d points ahead of pace (%s)", rb.RoundToInt(p.Delta), frame)
	case rules.Behind(p):
		return fmt.Sprintf("%d points under pace (%s)", rb.RoundToInt(-p.Delta), frame)
	default:
		return fmt.Sprintf("on pace (%s)", frame)
	}
}

func USD(n float64) string { return "$" + commaInt(rb.RoundToInt(n)) }

func USDk(n float64) string {
	if n >= 1000 {
		return "$" + rb.Fmt1(n/1000) + "k"
	}
	return fmt.Sprintf("$%d", rb.RoundToInt(n))
}

func At(epoch int64) string {
	t := time.Unix(epoch, 0).Local()
	return t.Format("Mon 01-02") + " " + clock.Time(t)
}

func commaInt(n int) string {
	s := strconv.Itoa(n)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteByte(s[i])
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
