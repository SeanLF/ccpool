package rhythm

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SeanLF/ccpool/internal/clock"
	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/paths"
	"github.com/SeanLF/ccpool/internal/rb"
)

var tsLit = []byte(`"timestamp":"`)

var blocks = []rune(" ▁▂▃▄▅▆▇█")

func window() int {
	return env.Int("CCPOOL_RHYTHM_WINDOW", 30)
}

func rStrong() float64 {
	return env.Float("CCPOOL_RHYTHM_R", 0.5)
}

func peakFrac() float64 {
	return env.Float("CCPOOL_RHYTHM_PEAK", 0.25)
}

type scanResult struct {
	hours [24]int
	wdays [7]int
	n     int
}

func scan(now int64) (res scanResult) {
	defer func() { _ = recover() }()

	lt := time.Unix(now, 0).In(time.Local)
	_, offSec := lt.Zone()
	offH := floorDiv(offSec, 3600)
	today := time.Date(lt.Year(), lt.Month(), lt.Day(), 0, 0, 0, 0, time.UTC)
	win := window()

	root := paths.Projects()
	var files []string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if path != root && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(d.Name(), ".") || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		files = append(files, path)
		return nil
	})

	workers := min(runtime.GOMAXPROCS(0), len(files))
	if workers < 1 {
		return res
	}
	jobs := make(chan string, len(files))
	for _, p := range files {
		jobs <- p
	}
	close(jobs)

	parts := make([]scanResult, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := range parts {
		go func(pr *scanResult) {
			defer wg.Done()
			for p := range jobs {
				scanFile(p, offH, today, win, pr)
			}
		}(&parts[w])
	}
	wg.Wait()

	for i := range parts {
		for h := range parts[i].hours {
			res.hours[h] += parts[i].hours[h]
		}
		for d := range parts[i].wdays {
			res.wdays[d] += parts[i].wdays[d]
		}
		res.n += parts[i].n
	}
	return res
}

func scanFile(path string, offH int, today time.Time, win int, res *scanResult) {
	defer func() { _ = recover() }()

	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for sc.Scan() {
		y, mo, dd, h, ok := lineTS(sc.Bytes())
		if !ok {
			continue
		}
		roll := floorDiv(h+offH, 24)
		date := time.Date(y, time.Month(mo), dd, 0, 0, 0, 0, time.UTC).AddDate(0, 0, roll)
		diff := int(today.Sub(date) / (24 * time.Hour))
		if diff < 0 || diff > win {
			continue
		}
		res.hours[floorMod(h+offH, 24)]++
		res.wdays[int(date.Weekday())]++
		res.n++
	}
}

func lineTS(line []byte) (y, mo, dd, h int, ok bool) {
	for {
		i := bytes.Index(line, tsLit)
		if i < 0 {
			return
		}
		p := line[i+len(tsLit):]
		if len(p) >= 14 && p[4] == '-' && p[7] == '-' && p[10] == 'T' && p[13] == ':' {
			y, ok1 := asciiInt(p[0:4])
			mo, ok2 := asciiInt(p[5:7])
			dd, ok3 := asciiInt(p[8:10])
			h, ok4 := asciiInt(p[11:13])
			if ok1 && ok2 && ok3 && ok4 {
				return y, mo, dd, h, true
			}
		}
		line = p
	}
}

func asciiInt(b []byte) (int, bool) {
	n := 0
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

func circ(counts [24]int) (r float64, n int) {
	for _, c := range counts {
		n += c
	}
	if n == 0 {
		return 0, 0
	}
	var s, c float64
	for h, cnt := range counts {
		a := 2 * math.Pi * float64(h) / 24
		s += float64(cnt) * math.Sin(a)
		c += float64(cnt) * math.Cos(a)
	}
	return math.Sqrt(s*s+c*c) / float64(n), n
}

func active(counts []int) []int {
	mx := 0
	for _, c := range counts {
		if c > mx {
			mx = c
		}
	}
	if mx == 0 {
		return []int{}
	}
	thr := float64(mx) * peakFrac()
	var out []int
	for i, c := range counts {
		if float64(c) >= thr {
			out = append(out, i)
		}
	}
	return out
}

func wakeWindow(activeHours []int) (int, int) {
	if len(activeHours) == 0 || len(activeHours) >= 24 {
		return 0, 24
	}
	sorted := append([]int(nil), activeHours...)
	sort.Ints(sorted)
	bestGap, gapStart := -1, sorted[0]
	for i, a := range sorted {
		b := sorted[(i+1)%len(sorted)]
		gap := floorMod(b-a-1, 24)
		if gap > bestGap {
			bestGap, gapStart = gap, a
		}
	}
	h0 := floorMod(gapStart+bestGap+1, 24)
	h1 := h0 + (24 - bestGap)
	if h1 > 24 {
		h1 -= 24
	}
	return h0, h1
}

func fmtSet(xs []int) string {
	s := append([]int(nil), xs...)
	sort.Ints(s)
	if len(s) == 1 {
		return fmt.Sprintf("%d", s[0])
	}
	if s[len(s)-1]-s[0] == len(s)-1 {
		return fmt.Sprintf("%d-%d", s[0], s[len(s)-1])
	}
	parts := make([]string, len(s))
	for i, x := range s {
		parts[i] = fmt.Sprintf("%d", x)
	}
	return strings.Join(parts, ",")
}

func Compact(n int) string {
	if n >= 1000 {
		return fmt.Sprintf("%dk", rb.RoundToInt(float64(n)/1000.0))
	}
	return fmt.Sprintf("%d", n)
}

func spark(counts [24]int) string {
	mx := 0
	for _, c := range counts {
		if c > mx {
			mx = c
		}
	}
	var b strings.Builder
	for _, c := range counts {
		idx := 0
		if mx != 0 {
			idx = rb.RoundToInt(float64(c) / float64(mx) * 8)
		}
		b.WriteRune(blocks[idx])
	}
	return b.String()
}

func Detect(r float64, hours [24]int, wdays [7]int) (profile, workDays, wakeHours string) {
	if r < rStrong() {
		return "even", "", ""
	}
	h0, h1 := wakeWindow(active(hours[:]))
	if h1 <= h0 {
		return "even", "", ""
	}
	wakeHours = fmt.Sprintf("%d-%d", h0, h1)
	days := active(wdays[:])
	if len(days) == 7 {
		return "workhours", "", wakeHours
	}
	return dayProfile(days), fmtSet(days), wakeHours
}

func dayProfile(days []int) string {
	if len(days) != 5 {
		return "custom"
	}
	for _, d := range days {
		if d < 1 || d > 5 {
			return "custom"
		}
	}
	return "weekdays"
}

func Suggestion(r float64, hours [24]int, wdays [7]int) string {
	profile, workDays, wakeHours := Detect(r, hours, wdays)
	if profile == "even" {
		if r < rStrong() {
			return "Your use spreads across the whole day, so a 24/7 pace fits you."
		}
		return "Your work hours cross midnight. A pace can only use hours inside one day, so a 24/7 pace fits you."
	}
	days := "every day"
	if workDays != "" {
		days = DaysLabel(workDays)
	}
	return "You use Claude Code in set hours, so a pace to those hours fits you: " + days + ", " + HoursLabel(wakeHours) + "."
}

var dayNames = [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

func DaysLabel(s string) string {
	parts := strings.Split(s, ",")
	for i, part := range parts {
		lo, hi, isRange := strings.Cut(strings.TrimSpace(part), "-")
		a, errA := strconv.Atoi(lo)
		if errA != nil || a < 0 || a > 6 {
			return s
		}
		parts[i] = dayNames[a]
		if isRange {
			b, errB := strconv.Atoi(hi)
			if errB != nil || b < 0 || b > 6 {
				return s
			}
			parts[i] += "-" + dayNames[b]
		}
	}
	return strings.Join(parts, ", ")
}

func HoursLabel(s string) string {
	lo, hi, ok := strings.Cut(s, "-")
	a, errA := strconv.Atoi(strings.TrimSpace(lo))
	b, errB := strconv.Atoi(strings.TrimSpace(hi))
	if !ok || errA != nil || errB != nil || a < 0 || b > 24 || a >= b {
		return s
	}
	end := clock.Hour(b % 24)
	return clock.Hour(a) + "-" + end
}

type Reading struct {
	R        float64
	Hours    [24]int
	Wdays    [7]int
	Messages int
	Days     int
}

func Read(now int64) Reading {
	d := scan(now)
	r, n := circ(d.hours)
	return Reading{R: r, Hours: d.hours, Wdays: d.wdays, Messages: n, Days: window()}
}

func Histogram(now int64) (r float64, hours [24]int, wdays [7]int) {
	rd := Read(now)
	return rd.R, rd.Hours, rd.Wdays
}

func Report(now int64) (lines []string) {
	defer func() {
		if recover() != nil && lines == nil {
			lines = []string{}
		}
	}()

	win := window()
	d := scan(now)
	if d.n == 0 {
		return []string{fmt.Sprintf("rhythm: no Claude Code use in the last %dd, so there is nothing to read yet.", win)}
	}

	r, n := circ(d.hours)
	busiest := indexOfMax(d.hours)
	quietest := indexOfMin(d.hours)
	_, offSec := time.Unix(now, 0).In(time.Local).Zone()
	off := fmt.Sprintf("UTC%+d", floorDiv(offSec, 3600))

	return []string{
		fmt.Sprintf("rhythm (last %dd · %s messages · local %s)", win, Compact(n), off),
		"  activity  " + spark(d.hours) + "  midnight to midnight",
		fmt.Sprintf("  busiest %s · quietest %s · active ~%dh a day", clock.Hour(busiest), clock.Hour(quietest), len(active(d.hours[:]))),
		"  " + Suggestion(r, d.hours, d.wdays),
		"  `ccpool config init` shows the pace it saves.",
	}
}

func indexOfMax(counts [24]int) int {
	best := 0
	for i, c := range counts {
		if c > counts[best] {
			best = i
		}
	}
	return best
}

func indexOfMin(counts [24]int) int {
	best := 0
	for i, c := range counts {
		if c < counts[best] {
			best = i
		}
	}
	return best
}

func floorDiv(a, b int) int {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

func floorMod(a, b int) int {
	m := a % b
	if m != 0 && ((m < 0) != (b < 0)) {
		m += b
	}
	return m
}
