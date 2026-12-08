package burn

import (
	"encoding/json"
	"os"
	"sort"
	"strings"

	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/store"
)

type Entry = map[string]any

const (
	dropReset = 5.0
	minSpanH  = 2.0
	minDelta  = 3.0

	recentSecs     = 1800.0
	recentMinSpanH = 0.08
	recentMinDelta = 2.0

	keepSecs = 14 * 86400

	resetJitter = 300.0
)

type Projection struct {
	BurnPerH   float64
	HoursToCap float64
	Wk         float64
	FirstT     int64
	LastT      int64
	Dpct       float64
}

type Recent struct {
	RatePerH   float64
	HoursToCap float64
	Val        float64
}

func num(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	}
	return 0, false
}

func tof(v any) float64 { f, _ := num(v); return f }

func Read(path string, now int64) (entries []Entry, readable bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []Entry{}, true
		}
		return nil, false
	}

	var parsed []Entry
	anyContent := false
	for l := range strings.SplitSeq(string(b), "\n") {
		if strings.TrimSpace(l) != "" {
			anyContent = true
		}
		if e := parse(l); e != nil {
			parsed = append(parsed, e)
		}
	}

	if len(parsed) == 0 && anyContent {
		return nil, false
	}

	cutoff := now - keepSecs
	kept := []Entry{}
	for _, e := range parsed {
		if t, ok := num(e["t"]); ok && int64(t) >= cutoff {
			kept = append(kept, e)
		}
	}
	sort.SliceStable(kept, func(i, j int) bool { return tof(kept[i]["t"]) < tof(kept[j]["t"]) })
	return kept, true
}

func WeeklyEnvelope(s *store.Store, now int64) ([]Entry, store.ReadState) {
	rows, st := s.EnvelopeWeekly(now)
	if st != store.StateOK {
		return nil, st
	}
	return envRowsToEntries(rows, "wk", "wk_reset"), store.StateOK
}

func FiveHourEnvelope(s *store.Store, now int64) ([]Entry, store.ReadState) {
	rows, st := s.EnvelopeFiveHour(now)
	if st != store.StateOK {
		return nil, st
	}
	return envRowsToEntries(rows, "ses", "ses_reset"), store.StateOK
}

func envRowsToEntries(rows []store.EnvRow, field, resetField string) []Entry {
	out := make([]Entry, 0, len(rows))
	for _, r := range rows {
		e := Entry{"t": r.T, field: r.Value}
		if r.Reset.Valid {
			e[resetField] = r.Reset.Int64
		}
		out = append(out, e)
	}
	return out
}

func parse(line string) Entry {
	e := rb.ParseObject([]byte(line))
	if e == nil {
		return nil
	}
	if _, ok := num(e["t"]); !ok {
		return nil
	}
	if _, ok := num(e["wk"]); !ok {
		return nil
	}
	return e
}

func Envelope(entries []Entry, field, resetField string) []Entry {
	if entries == nil {
		return nil
	}

	var latest float64
	hasLatest := false
	for _, e := range entries {
		_, fok := num(e[field])
		rv, rok := num(e[resetField])
		if fok && rok {
			if !hasLatest || rv > latest {
				latest = rv
			}
			hasLatest = true
		}
	}

	var out []Entry
	var running float64
	haveRunning := false
	for _, e := range entries {
		fv, fok := num(e[field])
		if !fok {
			continue
		}
		if hasLatest {
			rv, rok := num(e[resetField])
			if !rok || latest-rv > resetJitter {
				continue
			}
		} else if e[resetField] != nil {
			continue
		}
		if !haveRunning || fv > running {
			running = fv
		}
		haveRunning = true
		row := Entry{"t": e["t"], field: running}
		if hasLatest {
			row[resetField] = latest
		}
		out = append(out, row)
	}
	return out
}

func currentRun(entries []Entry) []Entry {
	if len(entries) < 2 {
		return entries
	}
	start := len(entries) - 1
	for i := len(entries) - 1; i >= 1; i-- {
		if tof(entries[i]["wk"]) < tof(entries[i-1]["wk"])-dropReset {
			break
		}
		if resetDiffers(entries[i]["wk_reset"], entries[i-1]["wk_reset"]) {
			break
		}
		start = i - 1
	}
	return entries[start:]
}

func resetDiffers(a, b any) bool {
	av, aok := num(a)
	bv, bok := num(b)
	if aok != bok {
		return true
	}
	if aok {
		return av != bv
	}
	return false
}

func Project(entries []Entry) (Projection, bool) {
	if len(entries) < 2 {
		return Projection{}, false
	}
	run := currentRun(entries)
	if len(run) < 2 {
		return Projection{}, false
	}
	first, last := run[0], run[len(run)-1]
	ft, lt := tof(first["t"]), tof(last["t"])
	dtH := (lt - ft) / 3600.0
	dpct := tof(last["wk"]) - tof(first["wk"])

	if dtH < minSpanH || dpct < minDelta {
		return Projection{}, false
	}
	burn := dpct / dtH
	return Projection{
		BurnPerH:   burn,
		HoursToCap: (100.0 - tof(last["wk"])) / burn,
		Wk:         tof(last["wk"]),
		FirstT:     int64(ft),
		LastT:      int64(lt),
		Dpct:       dpct,
	}, true
}

func trailingRun(entries []Entry, field string) []Entry {
	if len(entries) < 2 {
		return entries
	}
	start := len(entries) - 1
	for i := len(entries) - 1; i >= 1; i-- {
		if tof(entries[i][field]) < tof(entries[i-1][field])-dropReset {
			break
		}
		start = i - 1
	}
	return entries[start:]
}

func lsqSlope(run []Entry, field string) (float64, bool) {
	n := float64(len(run))
	t0 := tof(run[0]["t"])
	xs := make([]float64, len(run))
	ys := make([]float64, len(run))
	var sx, sy float64
	for i, e := range run {
		xs[i] = (tof(e["t"]) - t0) / 3600.0
		ys[i] = tof(e[field])
		sx += xs[i]
		sy += ys[i]
	}
	mx, my := sx/n, sy/n
	var den float64
	for _, x := range xs {
		den += (x - mx) * (x - mx)
	}
	if den == 0 {
		return 0, false
	}
	var numr float64
	for i := range xs {
		numr += (xs[i] - mx) * (ys[i] - my)
	}
	return numr / den, true
}

func ProjectRecent(entries []Entry, now int64, field string) (Recent, bool) {
	if len(entries) == 0 {
		return Recent{}, false
	}
	var recent []Entry
	for _, e := range entries {
		if t, ok := num(e["t"]); ok && int64(t) >= now-int64(recentSecs) {
			if _, ok := num(e[field]); ok {
				recent = append(recent, e)
			}
		}
	}
	if len(recent) < 3 {
		return Recent{}, false
	}
	run := trailingRun(recent, field)
	if len(run) < 3 {
		return Recent{}, false
	}
	spanH := (tof(run[len(run)-1]["t"]) - tof(run[0]["t"])) / 3600.0
	delta := tof(run[len(run)-1][field]) - tof(run[0][field])
	if spanH < recentMinSpanH || delta < recentMinDelta {
		return Recent{}, false
	}
	slope, ok := lsqSlope(run, field)
	if !ok || slope <= 0 {
		return Recent{}, false
	}
	last := tof(run[len(run)-1][field])
	return Recent{RatePerH: slope, HoursToCap: (100.0 - last) / slope, Val: last}, true
}
