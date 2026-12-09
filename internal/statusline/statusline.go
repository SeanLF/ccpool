package statusline

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/fmtx"
	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/settings"
	"github.com/muesli/termenv"
)

const (
	week      = 7 * 86400
	cacheWarn = 900
	cacheCrit = 180
)

type palette struct {
	reset, dim, yellow, red, bar, fill, bold, sep string
	tint                                          func(d int, bg bool) string
}

func loadPalette() palette {
	prof := colorProfile()

	seq := func(spec string) string {
		s := prof.Color(spec).Sequence(false)
		if s == "" {
			return ""
		}
		return "\x1b[" + s + "m"
	}

	attr := func(code string) string {
		if prof == termenv.Ascii {
			return ""
		}
		return code
	}

	bar := os.Getenv("CCPOOL_BAR_COLOR")
	if bar == "" {
		bar = "\x1b[2m"
	}
	bar = attr(bar)

	fill := ""
	if v := os.Getenv("CCPOOL_BAR_COLOR"); v != "" {
		fill = attr(v)
	}

	p := palette{
		reset:  attr("\x1b[0m"),
		dim:    attr("\x1b[2m"),
		yellow: seq("11"),
		red:    seq("9"),
		bar:    bar,
		fill:   fill,
		bold:   attr("\x1b[1m"),
	}
	p.sep = " " + p.dim + "·" + p.reset + " "
	p.tint = func(d int, bg bool) string {
		if prof == termenv.Ascii {
			return ""
		}
		if s := prof.Color(hexRGB(tintRGB(d))).Sequence(bg); s != "" {
			return "\x1b[" + s + "m"
		}
		return ""
	}
	return p
}

func colorProfile() termenv.Profile {
	if noColorEnv() {
		return termenv.Ascii
	}
	switch strings.ToLower(strings.TrimSpace(env.String("CCPOOL_COLOR", ""))) {
	case "256", "8bit":
		return termenv.ANSI256
	case "16", "ansi":
		return termenv.ANSI
	case "ascii", "none", "off":
		return termenv.Ascii
	case "auto":
		return termenv.NewOutput(os.Stdout).Profile
	default:
		return termenv.TrueColor
	}
}

func noColorEnv() bool {
	v, ok := os.LookupEnv("NO_COLOR")
	return (ok && v != "") || os.Getenv("TERM") == "dumb"
}

type barFunc func(usedFrac, paceFrac float64, d int, pal palette) string

func Render(data map[string]any, now int64) string { return render(data, now, dayBar) }

func render(data map[string]any, now int64, bar barFunc) string {
	pal := loadPalette()
	prof := settings.Profile()

	rl := typedHash(data, "rate_limits", "rate_limits")
	if rl == nil {
		rl = map[string]any{}
	}
	var nowGrp, sesGrp, wkGrp []string

	if cw := typedHash(data, "context_window", "context_window"); cw != nil {
		if ctx, ok := typedNum(cw, "used_percentage", "context_window.used_percentage"); ok {
			r := rb.RoundToInt(ctx)
			seg := pal.quiet("ctx") + " " + sev(pct(r), r, 70, 90, pal)
			if s := fmtSize(cw["context_window_size"]); s != "" {
				seg += " " + pal.dim + s + pal.reset
			}
			nowGrp = append(nowGrp, seg)
		}
	}

	if pc := typedHash(data, "prompt_cache", "prompt_cache"); pc != nil {
		if seen, _ := pc["caching_observed"].(bool); seen {
			warm, _ := pc["warm"].(bool)
			exp, hasExp := typedNum(pc, "expires_at", "prompt_cache.expires_at")
			left := int64(exp) - now
			switch {
			case warm && !hasExp:

			case !warm || left <= 0:
				nowGrp = append(nowGrp, pal.quiet("cache")+" "+pal.bold+pal.red+"cold"+pal.reset)
			case left < cacheWarn:
				col := pal.yellow
				if left < cacheCrit {
					col = pal.bold + pal.red
				}
				nowGrp = append(nowGrp, pal.quiet("cache")+" "+col+cacheLeft(left)+pal.reset)
			default:
				nowGrp = append(nowGrp, pal.quiet("cache "+cacheLeft(left)))
			}
		}
	}

	if fh := typedHash(rl, "five_hour", "five_hour"); fh != nil {
		if used, ok := typedNum(fh, "used_percentage", "five_hour.used_percentage"); ok {
			s := rb.RoundToInt(used)
			seg := pal.quiet("5h-ses") + " " + sev(pct(s), s, 80, 92, pal)
			if reset, ok := typedNum(fh, "resets_at", "five_hour.resets_at"); ok {
				seg += " " + pal.quiet(resetIn(int64(reset)-now))
			}
			sesGrp = append(sesGrp, seg)
		}
	}

	if sd := typedHash(rl, "seven_day", "seven_day"); sd != nil {
		used, hasUsed := typedNum(sd, "used_percentage", "seven_day.used_percentage")
		resetF, hasReset := typedNum(sd, "resets_at", "seven_day.resets_at")

		if hasUsed && !(hasReset && int64(resetF) <= now) {

			pctText := pct(rb.RoundToInt(min(max(used, 0), 1000)))
			if hasReset {
				reset := int64(resetF)
				pace := prof.ElapsedFraction(reset-week, now, reset)
				d := paceDelta(used, pace)
				look := needsYou(used, reset, now)
				tint := d
				if !look {
					tint = min(d, 0)
				}
				seg := pal.quiet("wk") + " " + bar(used/100.0, pace, tint, pal) + " " + weekPct(pctText, used, look, pal) +
					" " + pal.quiet(resetIn(reset-now))
				if v := verdict(used, d, look, reset, now, pal); v != "" {
					seg += " " + v
				}
				wkGrp = append(wkGrp, seg)
			} else {
				wkGrp = append(wkGrp, pal.quiet("wk")+" "+weekPct(pctText, used, false, pal))
			}
		}
	}

	return joinGroups(pal, wkGrp, nowGrp, sesGrp)
}

func RenderCompact(data map[string]any, now int64) string {
	pal := loadPalette()
	prof := settings.Profile()

	rl := typedHash(data, "rate_limits", "rate_limits")
	if rl == nil {
		rl = map[string]any{}
	}
	sd := typedHash(rl, "seven_day", "seven_day")
	if sd == nil {
		return ""
	}
	used, ok := typedNum(sd, "used_percentage", "seven_day.used_percentage")
	if !ok {
		return ""
	}

	if resetF, ok := typedNum(sd, "resets_at", "seven_day.resets_at"); ok && int64(resetF) <= now {
		return ""
	}

	r := rb.RoundToInt(used)
	parts := []string{fmt.Sprintf("pool %d%%", r)}

	if resetF, ok := typedNum(sd, "resets_at", "seven_day.resets_at"); ok {
		reset := int64(resetF)
		d := paceDelta(used, prof.ElapsedFraction(reset-week, now, reset))
		if d >= 1 || d <= -1 {
			switch {
			case d > 0 && needsYou(used, reset, now):
				parts = append(parts, fmt.Sprintf("%s+%d↑%s", pal.red, d, pal.reset))
			case d > 0:
				parts = append(parts, pal.quiet(fmt.Sprintf("+%d↑", d)))
			default:
				parts = append(parts, fmt.Sprintf("%s%d↓%s", pal.bar, d, pal.reset))
			}
		}
	}

	return strings.Join(parts, " ")
}

func sev(text string, pct int, warn, crit int, pal palette) string {
	if pct >= crit {
		return pal.red + text + pal.reset
	}
	if pct >= warn {
		return pal.yellow + text + pal.reset
	}
	return pal.quiet(text)
}

func (p palette) quiet(text string) string { return p.dim + text + p.reset }

func pct(n int) string {
	if n > 999 {
		return ">999%"
	}
	return fmt.Sprintf("%2d%%", n)
}

func resetIn(secs int64) string {
	secs = max(secs, 0)
	switch {
	case secs < 36000:
		return fmt.Sprintf("↻%dh%02dm", secs/3600, secs%3600/60)
	default:
		return fmt.Sprintf("↻%dd%02dh", secs/86400, secs%86400/3600)
	}
}

func cacheLeft(secs int64) string { return fmt.Sprintf("%02dm left", min(max(secs, 0), 3599)/60) }

func fmtSize(v any) string {
	if f, ok := rb.Num(v); ok {
		return fmtx.Size(f)
	}
	return ""
}

func paceDelta(used, paceFrac float64) int {
	return rb.RoundToInt(min(max(used-paceFrac*100, -999), 999))
}

func needsYou(used float64, reset, now int64) bool {
	return settings.Rules().PaceWarn(pool.GetPace(settings.Profile(), used, reset, now))
}

func weekPct(text string, used float64, look bool, pal palette) string {
	switch {
	case used >= 100:
		return pal.red + text + pal.reset
	case look:
		return text
	}
	return pal.quiet(text)
}

func verdict(used float64, d int, look bool, reset, now int64, pal palette) string {
	switch {
	case used >= 100:
		return ""
	case d >= 1 && look:
		c := pal.tint(d, false)
		if c == "" {
			c = pal.red
		}
		return c + fmt.Sprintf("%d%%↑", d) + pal.reset
	case d >= 1:
		return pal.quiet(fmt.Sprintf("%d%%↑", d))
	case -d >= 1 && settings.Rules().BurnDown(pool.Window{Used: used, Reset: reset}, now):
		return pal.yellow + fmt.Sprintf("%d%%↓", -d) + pal.reset
	case d <= -1:
		return pal.quiet(fmt.Sprintf("%d%%↓", -d))
	}
	return ""
}

func joinGroups(pal palette, groups ...[]string) string {
	var all []string
	for _, g := range groups {
		all = append(all, g...)
	}
	return strings.Join(all, pal.sep)
}

func typedHash(m map[string]any, key, label string) map[string]any {
	v, present := m[key]
	if v == nil {
		return nil
	}
	if h, ok := v.(map[string]any); ok {
		return h
	}
	if present {
		diag.Warn("segment not an object", "field", label, "got", fmt.Sprintf("%T", v))
	}
	return nil
}

func typedNum(m map[string]any, key, label string) (float64, bool) {
	v, present := m[key]
	if v == nil {
		return 0, false
	}
	if n, ok := v.(json.Number); ok {
		if f, err := n.Float64(); err == nil {
			return f, true
		}
	}
	if present {
		diag.Warn("segment not a number", "field", label, "got", fmt.Sprintf("%T", v))
	}
	return 0, false
}
