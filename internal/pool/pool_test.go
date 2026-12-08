package pool

import (
	"encoding/json"
	"testing"

	"github.com/SeanLF/ccpool/internal/profile"
)

func TestGetPaceUsesPassedProfile(t *testing.T) {
	const reset, now = int64(1_720_345_600), int64(1_720_345_600 - Week + 3*86400)
	uni := profile.Config{Days: map[int]bool{0: true, 1: true, 2: true, 3: true, 4: true, 5: true, 6: true}, H0: 0, H1: 24, Floor: 0.15}
	skew := profile.Config{Days: map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true}, H0: 9, H1: 17, Floor: 0.15}
	if a, b := GetPace(uni, 50, reset, now), GetPace(skew, 50, reset, now); a.ElapsedPct == b.ElapsedPct {
		t.Errorf("uniform and scheduled profiles gave the same ElapsedPct %v", a.ElapsedPct)
	}
}

func TestGetWindowBucketsJitteredReset(t *testing.T) {
	const now, reset = 1720000000, 1720300000
	snaps := []map[string]any{
		{"rate_limits": map[string]any{"seven_day": map[string]any{"used_percentage": json.Number("62"), "resets_at": json.Number("1720300000")}}},

		{"rate_limits": map[string]any{"seven_day": map[string]any{"used_percentage": json.Number("41"), "resets_at": json.Number("1720300004")}}},
	}

	w, ok := GetWindow(snaps, "seven_day", now, Week+86400)
	if !ok {
		t.Fatal("expected a live window")
	}
	if w.Used != 62 {
		t.Errorf("Used = %v, want 62 (max across the jitter bucket, not the outlier's 41)", w.Used)
	}
	if w.Reset != reset+4 {
		t.Errorf("Reset = %d, want %d (newest reset)", w.Reset, reset+4)
	}
}
