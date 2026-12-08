package profile

import (
	"strconv"
	"strings"
	"time"

	"github.com/SeanLF/ccpool/internal/env"
)

type Config struct {
	Days        map[int]bool
	H0, H1      int
	DayWeights  []float64
	HourWeights []float64
}

func Load() Config {
	name := strings.ToLower(env.String("CCPOOL_PACE_PROFILE", "even"))

	dayDefault := allDays()
	if name == "weekdays" || name == "workhours" {
		dayDefault = daySet(1, 5)
	}
	hourDefault := [2]int{0, 24}
	if name == "workhours" {
		hourDefault = [2]int{9, 17}
	}

	days := intSet(env.String("CCPOOL_WORK_DAYS", ""), dayDefault)
	h0, h1 := hours(env.String("CCPOOL_WAKE_HOURS", ""), hourDefault)

	var dayW, hourW []float64
	if name == "custom" {
		dayW = weights(env.String("CCPOOL_PACE_WEIGHTS", ""), 7)
		hourW = weights(env.String("CCPOOL_PACE_HOUR_WEIGHTS", ""), 24)
	}
	return Config{Days: days, H0: h0, H1: h1, DayWeights: dayW, HourWeights: hourW}
}

func floorValue() float64 {
	return env.Float("CCPOOL_PACE_FLOOR", 0.15)
}

func (c Config) Uniform() bool {
	if c.DayWeights != nil || c.HourWeights != nil {
		return false
	}
	if c.H0 > 0 || c.H1 < 24 {
		return false
	}
	for d := 0; d <= 6; d++ {
		if !c.Days[d] {
			return false
		}
	}
	return true
}

func (c Config) Scheduled() bool { return !c.Uniform() }

func (c Config) weight(wday, hour int) float64 {
	if c.DayWeights != nil {
		return c.DayWeights[wday] * c.HourWeights[hour]
	}
	if c.Days[wday] && hour >= c.H0 && hour < c.H1 {
		return 1.0
	}
	return floorValue()
}

func (c Config) weightAt(epoch int64) float64 {
	lt := time.Unix(epoch, 0).Local()
	return c.weight(int(lt.Weekday()), lt.Hour())
}

func (c Config) Integral(a, b int64) float64 {
	if b <= a {
		return 0.0
	}
	total := 0.0
	t := a
	for t < b {

		step := min(b-t, 3600-(t%3600))
		total += c.weightAt(t) * float64(step)
		t += step
	}
	return total
}

func (c Config) ElapsedFraction(windowStart, now, reset int64) float64 {
	span := reset - windowStart
	if span <= 0 {
		return 0.0
	}
	linear := clamp(float64(now-windowStart)/float64(span), 0.0, 1.0)
	if c.Uniform() {
		return linear
	}
	denom := c.Integral(windowStart, reset)
	if denom <= 0 {
		return linear
	}
	return clamp(c.Integral(windowStart, now)/denom, 0.0, 1.0)
}

func intSet(str string, def map[int]bool) map[int]bool {
	if strings.TrimSpace(str) == "" {
		return def
	}
	out := map[int]bool{}
	for part := range strings.SplitSeq(str, ",") {
		part = strings.TrimSpace(part)
		if lo, hi, ok := parseRange(part); ok {
			for d := lo; d <= hi; d++ {
				out[d] = true
			}
			continue
		}
		if n, err := strconv.Atoi(part); err == nil {
			out[n] = true
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
}

func parseRange(part string) (int, int, bool) {
	dash := strings.IndexByte(part, '-')
	if dash <= 0 || dash == len(part)-1 {
		return 0, 0, false
	}
	lo, err1 := strconv.Atoi(strings.TrimSpace(part[:dash]))
	hi, err2 := strconv.Atoi(strings.TrimSpace(part[dash+1:]))
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return lo, hi, true
}

func hours(str string, def [2]int) (int, int) {
	parts := strings.SplitN(str, "-", 2)
	if len(parts) != 2 {
		return def[0], def[1]
	}

	h0, err0 := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 0)
	h1, err1 := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 0)
	if err0 != nil || err1 != nil {
		return def[0], def[1]
	}
	return int(h0), int(h1)
}

func weights(str string, size int) []float64 {
	table := allOnes(size)
	if strings.TrimSpace(str) == "" {
		return table
	}
	for i, v := range strings.Split(str, ",") {
		if i >= size {
			break
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return allOnes(size)
		}
		table[i] = f
	}
	return table
}

func allDays() map[int]bool { return daySet(0, 6) }

func daySet(lo, hi int) map[int]bool {
	m := map[int]bool{}
	for d := lo; d <= hi; d++ {
		m[d] = true
	}
	return m
}

func allOnes(size int) []float64 {
	t := make([]float64, size)
	for i := range t {
		t[i] = 1.0
	}
	return t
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
