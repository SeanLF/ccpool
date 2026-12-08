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
