package analyzer

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/paths"
	"github.com/SeanLF/ccpool/internal/rb"
)

type ModelStat struct {
	Model string
	Turns int
	Out   int
}

type Result struct {
	Days          int
	ByModel       []ModelStat
	ExpTurns      int
	ExpOut        int
	ExpTrivial    int
	ExpTrivialOut int
	TrivialPct    float64
	TrivialOutPct float64
}

func lowOut() int {
	return env.Int("CCPOOL_LOW_OUTPUT", 500)
}

var tokLit = []byte("output_tokens")

type modelTally struct {
	Model string
	Turns int
	Out   int
}

type fileAgg struct {
	models                                      []modelTally
	expTurns, expOut, expTrivial, expTrivialOut int
}

func Review(days int, now int64) Result {
	cutoff := now - int64(days)*86400
	threshold := lowOut()
	res := Result{Days: days}

	files := jsonlFiles(paths.Projects())
	parts := make([]fileAgg, len(files))
	if workers := min(runtime.GOMAXPROCS(0), len(files)); workers > 0 {
		jobs := make(chan int, len(files))
		for i := range files {
			jobs <- i
		}
		close(jobs)
		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				for i := range jobs {
					scanReviewFile(files[i], cutoff, threshold, &parts[i])
				}
			}()
		}
		wg.Wait()
	}

	stats := map[string]*ModelStat{}
	var order []string
	for i := range parts {
		for _, mt := range parts[i].models {
			s := stats[mt.Model]
			if s == nil {
				s = &ModelStat{Model: mt.Model}
				stats[mt.Model] = s
				order = append(order, mt.Model)
			}
			s.Turns += mt.Turns
			s.Out += mt.Out
		}
		res.ExpTurns += parts[i].expTurns
		res.ExpOut += parts[i].expOut
		res.ExpTrivial += parts[i].expTrivial
		res.ExpTrivialOut += parts[i].expTrivialOut
	}

	res.ByModel = sortByTurns(stats, order)
	if res.ExpTurns > 0 {
		res.TrivialPct = 100.0 * float64(res.ExpTrivial) / float64(res.ExpTurns)
	}
	if res.ExpOut > 0 {
		res.TrivialOutPct = 100.0 * float64(res.ExpTrivialOut) / float64(res.ExpOut)
	}
	return res
}

func scanReviewFile(path string, cutoff int64, threshold int, agg *fileAgg) {
	info, err := os.Stat(path)
	if err != nil || info.ModTime().Unix() < cutoff {
		return
	}
	idx := map[string]int{}
	forEachLine(path, func(line []byte) {
		if !bytes.Contains(line, tokLit) {
			return
		}
		j := rb.ParseObject(line)
		if j == nil || asString(j["type"]) != "assistant" {
			return
		}
		msg, ok := j["message"].(map[string]any)
		if !ok {
			return
		}
		m := asString(msg["model"])

		if m == "" || m == "<synthetic>" || !containsFold(m, "claude") {
			return
		}
		u, ok := msg["usage"]
		if !ok || u == nil {
			return
		}
		ts := parseTS(asString(j["timestamp"]))
		if ts < cutoff {
			return
		}

		out := 0
		if um, ok := u.(map[string]any); ok {
			out = toI(um["output_tokens"])
		}
		tools := countToolUse(msg["content"])

		p, seen := idx[m]
		if !seen {
			p = len(agg.models)
			idx[m] = p
			agg.models = append(agg.models, modelTally{Model: m})
		}
		agg.models[p].Turns++
		agg.models[p].Out += out

		if !containsFold(m, "opus") && !containsFold(m, "fable") {
			return
		}
		agg.expTurns++
		agg.expOut += out
		if out < threshold && tools == 0 {
			agg.expTrivial++
			agg.expTrivialOut += out
		}
	})
}

func sortByTurns(stats map[string]*ModelStat, order []string) []ModelStat {
	out := make([]ModelStat, 0, len(order))
	for _, m := range order {
		out = append(out, *stats[m])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Turns > out[j].Turns })
	return out
}

func RenderCommand(args []string, now int64) string {
	days := 7
	if len(args) > 0 {
		if d := rb.ToI(args[0]); d > 0 {
			days = d
		}
	}
	return render(Review(days, now))
}

func ReviewCommand(args []string, now int64) {
	fmt.Print(RenderCommand(args, now))
}

func render(r Result) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Model provisioning review -- last %dd\n", r.Days)
	if len(r.ByModel) == 0 {
		b.WriteString("  no Claude turns found in the window.\n")
		return b.String()
	}
	n := min(len(r.ByModel), 6)
	for _, m := range r.ByModel[:n] {
		fmt.Fprintf(&b, "  %6d turns  %6dk out  %s\n", m.Turns, m.Out/1000, m.Model)
	}
	if r.ExpTurns > 0 {
		b.WriteString("\n")
		fmt.Fprintf(&b, "  Expensive-model turns (opus/fable): %d\n", r.ExpTurns)
		fmt.Fprintf(&b, "  ...low-complexity (little output, no tools): %d (%d%%) -- candidates to downshift to sonnet/haiku\n",
			r.ExpTrivial, rb.RoundToInt(r.TrivialPct))
		fmt.Fprintf(&b, "  ~%d%% of your expensive-model output tokens went to that trivial work.\n",
			rb.RoundToInt(r.TrivialOutPct))
	}
	b.WriteString("\n")
	b.WriteString("  caveat: effort isn't logged per-turn -- this proxies complexity from output volume +\n")
	b.WriteString("  tool-calls; `ultrathink`/thinking inflate output invisibly, so treat as a hint, not a verdict.\n")
	return b.String()
}

func jsonlFiles(base string) []string {
	var out []string
	_ = filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() && strings.HasSuffix(path, ".jsonl") {
			out = append(out, path)
		}
		return nil
	})
	return out
}

func forEachLine(path string, fn func([]byte)) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 1<<26)
	for sc.Scan() {
		fn(sc.Bytes())
	}
}

func countToolUse(v any) int {
	arr, ok := v.([]any)
	if !ok {
		return 0
	}
	n := 0
	for _, c := range arr {
		if cm, ok := c.(map[string]any); ok && asString(cm["type"]) == "tool_use" {
			n++
		}
	}
	return n
}

func parseTS(s string) int64 {
	if s == "" {
		return 0
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.Unix()
	}
	return 0
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func containsFold(s, sub string) bool { return strings.Contains(strings.ToLower(s), sub) }

func toI(v any) int {
	switch x := v.(type) {
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return int(i)
		}
		if f, err := x.Float64(); err == nil {
			return int(f)
		}
		return 0
	case string:
		return rb.ToI(x)
	default:
		return 0
	}
}
