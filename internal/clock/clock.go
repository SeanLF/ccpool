package clock

import (
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/SeanLF/ccpool/internal/env"
)

func Mode() int {
	switch strings.ToLower(strings.TrimSpace(env.String("CCPOOL_CLOCK", "24"))) {
	case "12":
		return 12
	case "auto":
		return detect()
	default:
		return 24
	}
}

func detect() int {
	out, err := exec.Command("defaults", "read", "-g", "AppleICUForce24HourTime").Output()
	if err != nil {
		return 24
	}
	if strings.TrimSpace(string(out)) == "0" {
		return 12
	}
	return 24
}

func H12() bool { return Mode() == 12 }

func Hour(h int) string {
	if !H12() {
		return fmt.Sprintf("%02d:00", h)
	}
	switch {
	case h == 0:
		return "12am"
	case h == 12:
		return "12pm"
	case h < 12:
		return fmt.Sprintf("%dam", h)
	default:
		return fmt.Sprintf("%dpm", h-12)
	}
}

func Time(t time.Time) string {
	if H12() {
		return t.Format("3:04pm")
	}
	return t.Format("15:04")
}
