package fmtx

import (
	"fmt"

	"github.com/SeanLF/ccpool/internal/rb"
)

func Size(n float64) string {
	if n <= 0 {
		return ""
	}
	if n >= 1_000_000 {
		return fmt.Sprintf("%dM", rb.RoundToInt(n/1_000_000.0))
	}
	return fmt.Sprintf("%dk", rb.RoundToInt(n/1000.0))
}

func Dur(secs int64) string {
	if secs <= 0 {
		return "now"
	}
	d := secs / 86400
	r := secs % 86400
	if d > 0 {
		return fmt.Sprintf("%dd %dh", d, r/3600)
	}
	return fmt.Sprintf("%dh %dm", r/3600, (r%3600)/60)
}
