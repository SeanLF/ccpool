package statusline

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/settings"
)

func TestRenderSuppressesPastResetWeekly(t *testing.T) {
	now := int64(1_800_000_000)
	data := rb.ParseObject([]byte(fmt.Sprintf(
		`{"rate_limits":{"seven_day":{"used_percentage":88,"resets_at":%d}}}`, now-3600,
	)))
	if out := Render(data, now); strings.Contains(out, "88%") {
		t.Fatalf("stale post-reset weekly should be suppressed in Render, got: %q", out)
	}
	if out := RenderCompact(data, now); strings.Contains(out, "88%") {
		t.Fatalf("stale post-reset weekly should be suppressed in RenderCompact, got: %q", out)
	}
}

func TestRenderShowsLiveWeekly(t *testing.T) {
	now := int64(1_800_000_000)
	data := rb.ParseObject([]byte(fmt.Sprintf(
		`{"rate_limits":{"seven_day":{"used_percentage":88,"resets_at":%d}}}`, now+3600,
	)))
	if out := Render(data, now); !strings.Contains(out, "88%") {
		t.Fatalf("live weekly should render, got: %q", out)
	}
}

func TestWeekRedOnlyWhenPaceWarns(t *testing.T) {
	t.Setenv("TZ", "UTC")
	for _, k := range []string{"NO_COLOR", "TERM", "CCPOOL_COLOR", "CCPOOL_BAR_COLOR"} {
		t.Setenv(k, "")
	}
	const reset = int64(1_720_345_600)
	red := loadPalette().red
	for _, prof := range []string{"", "weekdays", "workhours"} {
		t.Setenv("CCPOOL_PACE_PROFILE", prof)
		for now := reset - week + 1800; now < reset; now += 9*3600 + 1234 {
			for used := 0.0; used <= 100; used += 2.9 {
				data := rb.ParseObject([]byte(fmt.Sprintf(
					`{"rate_limits":{"seven_day":{"used_percentage":%g,"resets_at":%d}}}`, used, reset,
				)))

				out := Render(data, now)
				cells := out[strings.Index(out, "wk"):strings.LastIndex(out, "%")]
				gotRed := strings.Contains(cells, red) || strings.Contains(cells, "\x1b[38;2;") || strings.Contains(cells, "\x1b[48;2;")
				wantRed := settings.Rules().PaceWarn(pool.GetPace(settings.Profile(), used, reset, now))
				if gotRed != wantRed {
					t.Fatalf("profile=%q used=%.1f now=%d: red=%v, pace warns=%v", prof, used, now, gotRed, wantRed)
				}
			}
		}
	}
}

func TestResetInFixedWidth(t *testing.T) {
	for secs := int64(-60); secs <= week; secs += 60 {
		if got := resetIn(secs); utf8.RuneCountInString(got) != 6 {
			t.Fatalf("resetIn(%d) = %q, %d runes, want 6", secs, got, utf8.RuneCountInString(got))
		}
	}
}
