package configcmd

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/SeanLF/ccpool/internal/clock"
	"github.com/SeanLF/ccpool/internal/config"
	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/paths"
	"github.com/SeanLF/ccpool/internal/rhythm"
)

func Detect(now int64) *config.Config {
	return detectFrom(rhythm.Histogram(now))
}

func detectFrom(r float64, hours [24]int, wdays [7]int) *config.Config {
	profile, workDays, wakeHours := rhythm.Detect(r, hours, wdays)

	clockMode := strconv.Itoa(clock.Mode())
	cfg := &config.Config{Clock: &clockMode}

	if profile == "even" {
		return cfg
	}

	if workDays == "" && wakeHours != "" {
		workDays = "0-6"
	}

	pace := &config.Pace{}
	if workDays != "" {
		pace.WorkDays = new(workDays)
	}
	if wakeHours != "" {
		pace.WakeHours = new(wakeHours)
	}
	cfg.Pace = pace
	return cfg
}

type setting struct {
	key, def, label string
}

var settings = []setting{
	{"CCPOOL_PACE_PROFILE", "even", "pace.profile"},
	{"CCPOOL_WORK_DAYS", "", "pace.work_days"},
	{"CCPOOL_WAKE_HOURS", "", "pace.wake_hours"},
	{"CCPOOL_PACE_FLOOR", "0.15", "pace.floor"},
	{"CCPOOL_PACE_WEIGHTS", "", "pace.weights"},
	{"CCPOOL_PACE_HOUR_WEIGHTS", "", "pace.hour_weights"},
	{"CCPOOL_DOWNSHIFT", "auto", "downshift.mode"},
	{"CCPOOL_DOWNSHIFT_MODEL", "haiku", "downshift.model"},
	{"CCPOOL_DOWNSHIFT_EFFORT", "low", "downshift.effort"},
	{"CCPOOL_CLOCK", "24", "clock"},
	{"CCPOOL_COLOR", "", "colour"},
	{"USAGE_TIER", "max_20x", "tier"},
	{"CCPOOL_HISTORY_KEEP_DAYS", "30", "history.keep_days"},
	{"CCPOOL_HISTORY_MIN_INTERVAL", "60", "history.min_interval"},
}

func Show(now int64) (lines []string, code int) {
	c, err := config.Load()
	if err != nil {
		return []string{fmt.Sprintf("ccpool: config file %s is corrupt: %v", paths.Config(), err)}, 2
	}

	lines = append(lines, fmt.Sprintf("%-26s %-12s (%s)", "setting", "value", "source"))
	enabledVal, enabledSrc := resolveEnabled(c)
	lines = append(lines, fmt.Sprintf("%-26s %-12s (%s)", "enabled", enabledVal, enabledSrc))
	for _, s := range settings {
		v, src := env.Resolve(s.key, s.def)
		lines = append(lines, fmt.Sprintf("%-26s %-12s (%s)", s.label, v, src))
	}
	return lines, 0
}

func resolveEnabled(c *config.Config) (value, source string) {
	if v, ok := os.LookupEnv("CCPOOL_ENABLED"); ok {
		on := v != "0" && !strings.EqualFold(v, "false")
		return strconv.FormatBool(on), "env"
	}
	if c.Enabled != nil {
		return strconv.FormatBool(*c.Enabled), "file"
	}
	return "true", "default"
}

type Entry struct {
	Key, Value, Why string
	Add             bool
}

type Plan struct {
	Path    string
	Entries []Entry
	Changed bool
	final   *config.Config
}

func MakePlan(now int64) (Plan, error) {
	path := paths.Config()
	existing, err := config.Load()
	if err != nil {
		return Plan{}, fmt.Errorf("config file %s is corrupt: %w", path, err)
	}
	before, err := json.Marshal(existing)
	if err != nil {
		return Plan{}, err
	}
	rd := rhythm.Read(now)
	detected := detectFrom(rd.R, rd.Hours, rd.Wdays)

	var entries []Entry
	if existing.Clock != nil {
		entries = append(entries, Entry{Key: "clock", Value: clockLabel(*existing.Clock) + " (already set)"})
	} else {
		entries = append(entries, Entry{
			Key: "clock", Value: clockLabel(*detected.Clock),
			Why: "how times show in the statusline and reports", Add: true,
		})
	}
	switch {
	case existing.Pace != nil:
		entries = append(entries, Entry{Key: "pace", Value: paceLabel(existing.Pace) + " (already set)"})
	case detected.Pace != nil:
		entries = append(entries, Entry{
			Key: "pace", Value: paceLabel(detected.Pace), Add: true,
			Why: fmt.Sprintf("your work rhythm, from %s messages in your last %dd of Claude Code use", rhythm.Compact(rd.Messages), rd.Days),
		})
	case rd.Messages == 0:
		entries = append(entries, Entry{
			Key: "pace", Value: "24/7 (default)",
			Why: fmt.Sprintf("no Claude Code use in the last %dd to learn your rhythm from yet", rd.Days),
		})
	default:
		entries = append(entries, Entry{
			Key: "pace", Value: "24/7 (default)",
			Why: fmt.Sprintf("no clear work hours in your last %dd of Claude Code use", rd.Days),
		})
	}

	final := config.Merge(existing, detected)
	after, err := json.Marshal(final)
	if err != nil {
		return Plan{}, err
	}
	return Plan{Path: path, Entries: entries, Changed: string(after) != string(before), final: final}, nil
}

func (p Plan) Apply() error {
	if !p.Changed {
		return nil
	}
	return config.Write(p.Path, p.final)
}

func clockLabel(mode string) string {
	if mode == "12" {
		return "12-hour"
	}
	return "24-hour"
}

var dayNames = [7]string{"Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}

func paceLabel(p *config.Pace) string {
	if p.WorkDays == nil && p.WakeHours == nil {
		return "custom"
	}
	days := "every day"
	if p.WorkDays != nil && *p.WorkDays != "0-6" {
		days = daysLabel(*p.WorkDays)
	}
	if p.WakeHours == nil {
		return days
	}
	return days + ", " + hoursLabel(*p.WakeHours)
}

func daysLabel(s string) string {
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

func hoursLabel(s string) string {
	lo, hi, ok := strings.Cut(s, "-")
	a, errA := strconv.Atoi(strings.TrimSpace(lo))
	b, errB := strconv.Atoi(strings.TrimSpace(hi))
	if !ok || errA != nil || errB != nil || a < 0 || b > 24 || a >= b {
		return s
	}
	end := clock.Hour(b % 24)
	return clock.Hour(a) + "-" + end
}

func Init(args []string, now int64) (lines []string, code int) {
	apply := hasFlag(args, "--apply")
	force := hasFlag(args, "--force")

	detected := Detect(now)

	final := detected
	if !force {
		existing, err := config.Load()
		if err != nil {
			return []string{fmt.Sprintf("ccpool: config file %s is corrupt: %v", paths.Config(), err)}, 2
		}
		final = config.Merge(existing, detected)
	}

	b, err := json.MarshalIndent(final, "", "  ")
	if err != nil {
		return []string{fmt.Sprintf("ccpool: couldn't render the detected config: %v", err)}, 2
	}

	if !apply {
		return []string{
			"ccpool config init -- DRY RUN. This is what would be written to " + paths.Config() + ":",
			string(b),
			"",
			"Run `ccpool config init --apply` to write it.",
		}, 0
	}

	if err := config.Write(paths.Config(), final); err != nil {
		return []string{fmt.Sprintf("ccpool: couldn't write %s: %v", paths.Config(), err)}, 2
	}
	return []string{"ccpool config init: wrote " + paths.Config()}, 0
}

func hasFlag(args []string, want string) bool {
	return slices.Contains(args, want)
}
