package calib

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/store"
)

const (
	ttlDefault        = 21600
	blocksTTL         = 120
	ccusageCmdDefault = "npx -y ccusage@20"
	blocksKey         = "blocks"
)

func ttl() int {
	return env.Int("CCPOOL_CALIB_TTL", ttlDefault)
}

func ccusageCmd() string {
	if v := os.Getenv("CCPOOL_CCUSAGE_CMD"); v != "" {
		return v
	}
	return ccusageCmdDefault
}

func DollarPerPct(s *store.Store, now int64, force bool) (float64, bool) {
	cached := ReadCache(s)
	if !force && cached != nil {
		if at, ok := numField(cached, "at"); ok && now-int64(at) < int64(ttl()) {
			if dpp, ok := cachedDPP(cached); ok {
				return dpp, true
			}
		}
	}
	if dpp, ok := compute(s, now); ok {
		WriteCache(s, dpp, now)
		return dpp, true
	}

	if cached != nil {
		if f, ok := cachedDPP(cached); ok {
			return f, true
		}
	}
	return 0, false
}

func Stale(s *store.Store, now int64) bool {
	c := ReadCache(s)
	if c == nil {
		return true
	}
	if _, ok := cachedDPP(c); !ok {
		return true
	}
	at, _ := numField(c, "at")
	return now-int64(at) >= int64(ttl())
}

func WriteCache(s *store.Store, dpp float64, at int64) {
	if s == nil {
		return
	}
	b, err := json.Marshal(struct {
		Dpp float64 `json:"dpp"`
		At  int64   `json:"at"`
	}{dpp, at})
	if err != nil {
		return
	}
	_ = s.PutKV(calibKey, b)
}

func compute(s *store.Store, now int64) (float64, bool) {
	runs := wkRuns(s)
	if len(runs) == 0 {
		return 0, false
	}
	blocks, ok := ccusageBlocks(s, now)
	if !ok || len(blocks) == 0 {
		return 0, false
	}
	var wcs []windowCost
	for _, r := range runs {
		c := costBetween(blocks, r.t0, r.t1)
		if c <= 0 {
			continue
		}
		wcs = append(wcs, windowCost{cost: c, dw: r.dw})
	}
	dpp, ok := combineWindows(wcs)
	if !ok {
		return 0, false
	}
	return rb.RoundN(dpp, 4), true
}

type block struct {
	s, e int64
	cost float64
}

func costBetween(blocks []block, t0, t1 int64) float64 {
	total := 0.0
	for _, b := range blocks {
		ov := min(b.e, t1) - max(b.s, t0)
		if ov <= 0 {
			continue
		}
		total += b.cost * float64(ov) / float64(b.e-b.s)
	}
	return total
}

func CostSince(s *store.Store, t0, t1 int64) (float64, bool) {
	blocks, ok := ccusageBlocks(s, time.Now().Unix())
	if !ok {
		return 0, false
	}
	return costBetween(blocks, t0, t1), true
}

var anthropicRe = regexp.MustCompile(`(?i)claude|anthropic`)

func ccusageBlocks(s *store.Store, now int64) ([]block, bool) {
	blocks, ok, shapeOK := decodeBlocks(ccusageRaw(s, now))
	if !shapeOK {
		os.Stderr.WriteString("[ccpool] ccusage (" + ccusageCmd() + ") returned an unexpected shape (no 'blocks' array); $ readout disabled until fixed\n")
	}
	return blocks, ok
}

func decodeBlocks(out string) (blocks []block, ok, shapeOK bool) {
	if strings.TrimSpace(out) == "" {
		return nil, false, true
	}
	var doc any
	dec := json.NewDecoder(strings.NewReader(out))
	dec.UseNumber()
	if err := dec.Decode(&doc); err != nil {
		return nil, false, true
	}
	arr := blocksArray(doc)
	if arr == nil {
		return nil, false, false
	}
	for _, item := range arr {
		b, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if isGap, _ := b["isGap"].(bool); isGap {
			continue
		}
		if !allAnthropic(b["models"]) {
			continue
		}
		s, ok1 := parseTime(str(b["startTime"]))
		endStr := str(b["actualEndTime"])
		if endStr == "" {
			endStr = str(b["endTime"])
		}
		e, ok2 := parseTime(endStr)
		c, ok3 := rb.Num(b["costUSD"])
		if !ok1 || !ok2 || !ok3 || e <= s {
			continue
		}
		blocks = append(blocks, block{s: s, e: e, cost: c})
	}
	return blocks, true, true
}

func blocksCache(s *store.Store) (raw string, at float64, ok bool) {
	if s == nil {
		return "", 0, false
	}
	b, present, _ := s.GetKV(blocksKey)
	if !present {
		return "", 0, false
	}
	var c map[string]any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(&c) != nil {
		return "", 0, false
	}
	raw, _ = c["raw"].(string)
	at, _ = numField(c, "at")
	return raw, at, raw != ""
}

func CachedCumulativeCost(s *store.Store) (float64, bool) {
	raw, _, ok := blocksCache(s)
	if !ok {
		return 0, false
	}
	blocks, ok, _ := decodeBlocks(raw)
	if !ok {
		return 0, false
	}
	total := 0.0
	for _, b := range blocks {
		total += b.cost
	}
	return total, true
}

func allAnthropic(v any) bool {
	models, ok := v.([]any)
	if !ok || len(models) == 0 {
		return true
	}
	for _, m := range models {
		if !anthropicRe.MatchString(str(m)) {
			return false
		}
	}
	return true
}

func blocksArray(doc any) []any {
	if arr, ok := doc.([]any); ok {
		return arr
	}
	if m, ok := doc.(map[string]any); ok {
		if arr, ok := m["blocks"].([]any); ok {
			return arr
		}
	}
	return nil
}

func ccusageRaw(s *store.Store, now int64) string {
	if raw, at, ok := blocksCache(s); ok && now-int64(at) < blocksTTL {
		return raw
	}

	cmd := exec.Command("sh", "-c", ccusageCmd()+" blocks --json 2>/dev/null")
	outBytes, _ := cmd.Output()
	raw := string(outBytes)
	if s != nil && strings.TrimSpace(raw) != "" {
		if b, err := json.Marshal(map[string]any{"raw": raw, "at": now}); err == nil {
			_ = s.PutKV(blocksKey, b)
		}
	}
	return raw
}

type wkRun struct {
	t0, t1 int64
	dw     float64
}

type windowCost struct {
	cost, dw float64
}

const (
	minRunDW      = 3
	minRunDT      = 3600
	guardDropTol  = 2
	guardDropDur  = 3600
	calibWindowsN = 3
	disagreeRatio = 3.0
)

func calibWindows() int { return env.Int("CCPOOL_CALIB_WINDOWS", calibWindowsN) }

func wkRuns(s *store.Store) []wkRun {
	if s == nil {
		return nil
	}
	pts, pst := s.WkPoints()
	if pst != store.StateOK {
		return nil
	}
	return runsFromPoints(pts)
}

func runsFromPoints(pts []store.WkPoint) []wkRun {
	var runs []wkRun
	for i := 0; i < len(pts); {
		bnd := pts[i].Bnd
		j := i
		for j < len(pts) && pts[j].Bnd == bnd {
			j++
		}
		if r, ok := boundaryRun(pts[i:j], bnd); ok {
			runs = append(runs, r)
		}
		i = j
	}
	if k := calibWindows(); k > 0 && len(runs) > k {
		runs = runs[len(runs)-k:]
	}
	return runs
}

func boundaryRun(pts []store.WkPoint, bnd int64) (wkRun, bool) {
	var win []store.WkPoint
	for _, p := range pts {
		if p.Minute <= bnd {
			win = append(win, p)
		}
	}
	if len(win) < 2 {
		return wkRun{}, false
	}
	if hasSustainedDecrease(win) {
		return wkRun{}, false
	}
	first, last := win[0], win[len(win)-1]
	maxWk := first.Wk
	for _, p := range win {
		maxWk = max(maxWk, p.Wk)
	}
	dw := maxWk - first.Wk
	if dw < minRunDW || last.Minute-first.Minute < minRunDT {
		return wkRun{}, false
	}
	return wkRun{t0: first.Minute, t1: last.Minute, dw: dw}, true
}

func hasSustainedDecrease(pts []store.WkPoint) bool {
	rm := pts[0].Wk
	var dipStart int64
	dipping := false
	for _, p := range pts {
		if p.Wk < rm-guardDropTol {
			if !dipping {
				dipping, dipStart = true, p.Minute
			} else if p.Minute-dipStart >= guardDropDur {
				return true
			}
		} else {
			dipping = false
			rm = max(rm, p.Wk)
		}
	}
	return false
}

func combineWindows(wcs []windowCost) (float64, bool) {
	if len(wcs) == 0 {
		return 0, false
	}
	if len(wcs) >= 2 {
		lo, hi := wcs[0].cost/wcs[0].dw, wcs[0].cost/wcs[0].dw
		for _, w := range wcs {
			d := w.cost / w.dw
			lo, hi = min(lo, d), max(hi, d)
		}
		if lo > 0 && hi/lo > disagreeRatio {
			w := wcs[len(wcs)-1]
			return w.cost / w.dw, true
		}
	}
	totCost, totDW := 0.0, 0.0
	for _, w := range wcs {
		totCost += w.cost
		totDW += w.dw
	}
	if totDW == 0 {
		return 0, false
	}
	return totCost / totDW, true
}

func numField(m map[string]any, key string) (float64, bool) { return rb.Num(m[key]) }

func cachedDPP(m map[string]any) (float64, bool) { return rb.Num(m["dpp"]) }

func str(v any) string {
	s, _ := v.(string)
	return s
}

func parseTime(s string) (int64, bool) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Unix(), true
		}
	}
	return 0, false
}
