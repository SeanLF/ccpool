package history

import (
	"strconv"
	"testing"

	"github.com/SeanLF/ccpool/internal/rb"
)

const now = int64(1_720_000_000)

func ptr[T any](v T) *T { return &v }

func TestBuildInvalid(t *testing.T) {
	for name, j := range map[string]string{
		"no rate_limits": `{}`,
		"no seven_day":   `{"rate_limits":{"five_hour":{"used_percentage":3}}}`,
		"no pct":         `{"rate_limits":{"seven_day":{}}}`,
		"string pct":     `{"rate_limits":{"seven_day":{"used_percentage":"x"}}}`,
		"negative":       `{"rate_limits":{"seven_day":{"used_percentage":-1}}}`,
		"epoch leak":     `{"rate_limits":{"seven_day":{"used_percentage":1783720704}}}`,
	} {
		if _, ok := Build(rb.ParseObject([]byte(j)), now); ok {
			t.Errorf("%s: ok, want false", name)
		}
	}
}

func TestBuildFields(t *testing.T) {
	p := rb.ParseObject([]byte(`{"rate_limits":{"seven_day":{"used_percentage":101,"resets_at":1720100000},"five_hour":{"used_percentage":12,"resets_at":1720003600}},"session_id":"s1","cost":{"total_cost_usd":6.25}}`))
	r, ok := Build(p, now)
	if !ok {
		t.Fatal("not ok")
	}
	if r.T != now || r.Wk != 100 || *r.WkReset != 1720100000 || *r.Ses != 12 || *r.SesReset != 1720003600 || *r.Cost != 6.25 || *r.Session != "s1" || r.CcusageCost != nil {
		t.Fatalf("row = %+v", r)
	}
}

func TestBuildClampsResets(t *testing.T) {
	far := now + maxResetAhead + 1
	p := rb.ParseObject([]byte(`{"rate_limits":{"seven_day":{"used_percentage":45,"resets_at":` + strconv.FormatInt(far, 10) + `},"five_hour":{"used_percentage":12,"resets_at":` + strconv.FormatInt(far, 10) + `}}}`))
	r, ok := Build(p, now)
	if !ok || r.WkReset != nil || r.SesReset != nil {
		t.Fatalf("row = %+v ok = %v", r, ok)
	}
	edge := now + maxResetAhead
	p = rb.ParseObject([]byte(`{"rate_limits":{"seven_day":{"used_percentage":45,"resets_at":` + strconv.FormatInt(edge, 10) + `}}}`))
	r, _ = Build(p, now)
	if r.WkReset == nil || *r.WkReset != edge {
		t.Fatalf("edge reset dropped: %+v", r.WkReset)
	}
}

func TestSkip(t *testing.T) {
	last := Row{T: now, Wk: 45, WkReset: ptr(int64(5)), Ses: ptr(10.0)}
	cases := []struct {
		name string
		last *Row
		r    Row
		at   int64
		want bool
	}{
		{"nil last", nil, last, now, false},
		{"wk changed", &last, Row{Wk: 46, WkReset: ptr(int64(5)), Ses: ptr(10.0)}, now + 1, false},
		{"wk reset changed", &last, Row{Wk: 45, WkReset: ptr(int64(6)), Ses: ptr(10.0)}, now + 1, false},
		{"same ses", &last, Row{Wk: 45, WkReset: ptr(int64(5)), Ses: ptr(10.0)}, now + 1, true},
		{"ses moved inside interval", &last, Row{Wk: 45, WkReset: ptr(int64(5)), Ses: ptr(11.0)}, now + 59, true},
		{"ses moved at interval", &last, Row{Wk: 45, WkReset: ptr(int64(5)), Ses: ptr(11.0)}, now + 60, false},
	}
	for _, c := range cases {
		if got := Skip(c.last, c.r, c.at, 60); got != c.want {
			t.Errorf("%s: Skip = %v, want %v", c.name, got, c.want)
		}
	}
}
