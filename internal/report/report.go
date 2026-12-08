package report

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/SeanLF/ccpool/internal/calib"
	"github.com/SeanLF/ccpool/internal/clock"
	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/fmtx"
	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/profile"
	"github.com/SeanLF/ccpool/internal/rb"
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

func margin() float64 {
	return env.Float("CCPOOL_PACE_MARGIN", 3)
}

func coast() int64 {
	return env.Int64("CCPOOL_COAST_SECS", 43200)
}

func ResolveWeekly(s *store.Store, now int64) (Weekly, bool) {
	snaps := pool.LoadSnapshots(s)
	w, ok := pool.GetWindow(snaps, "seven_day", now, pool.Week+86400)
	if !ok {
		return Weekly{}, false
	}
	age, _ := pool.DataAge(snaps, now)
	res := Weekly{Used: w.Used, Reset: w.Reset, Age: age, Confidence: Fresh}
	if age <= pool.Stale() {
		return res, true
	}

	if dpp, ok := calib.DollarPerPct(s, now, false); ok {
		if accrued, ok := calib.CostSince(s, now-age, now); ok && accrued >= 0 {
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
		return "  ·  ~estimated (snapshot " + fmtx.Dur(w.Age) + " old + accrued cost)"
	case Stale:
		return "  ·  ⚠ stale: snapshot " + fmtx.Dur(w.Age) + " old, may be behind (open Claude Code)"
	default:
		if w.Age > 300 {
			return fmt.Sprintf("  ·  data %dm old", w.Age/60)
		}
		return ""
	}
}

func PacePhrase(p pool.Pace) string {
	if p.ToReset < coast() {
		return "reset in " + fmtx.Dur(p.ToReset) + " -- unspent budget is use-it-or-lose-it, burn freely"
	}
	frame := "of the week elapsed"
	if profile.Load().Scheduled() {
		frame = "of your work-rhythm pace"
	}
	el := rb.RoundToInt(p.ElapsedPct)
	m := margin()
	switch {
	case p.Delta > m:
		return fmt.Sprintf("%d pts AHEAD of pace (%d%% %s) -- burning fast", rb.RoundToInt(p.Delta), el, frame)
	case p.Delta < -m:
		return fmt.Sprintf("%d pts under pace (%d%% %s) -- banked headroom", rb.RoundToInt(-p.Delta), el, frame)
	default:
		return fmt.Sprintf("on pace (~%d%% %s)", el, frame)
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
