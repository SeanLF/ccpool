package history

import "github.com/SeanLF/ccpool/internal/rb"

const maxResetAhead = 30 * 86400

type Row struct {
	T           int64
	Wk          float64
	WkReset     *int64
	Ses         *float64
	SesReset    *int64
	Cost        *float64
	Session     *string
	CcusageCost *float64
}

func Build(payload map[string]any, now int64) (Row, bool) {
	rl, ok := payload["rate_limits"].(map[string]any)
	if !ok {
		return Row{}, false
	}
	sd, ok := rl["seven_day"].(map[string]any)
	if !ok {
		return Row{}, false
	}
	wk, ok := rb.Num(sd["used_percentage"])
	if !ok {
		return Row{}, false
	}
	wk, ok = sanePct(wk)
	if !ok {
		return Row{}, false
	}

	r := Row{
		T:       now,
		Wk:      wk,
		WkReset: intPtr(sd["resets_at"]),
		Cost:    costPtr(payload),
		Session: sessionPtr(payload),
	}
	if fh, ok := rl["five_hour"].(map[string]any); ok {
		r.Ses = sanePctPtr(fh["used_percentage"])
		r.SesReset = intPtr(fh["resets_at"])
	}

	if r.WkReset != nil && *r.WkReset > now+maxResetAhead {
		r.WkReset = nil
	}
	if r.SesReset != nil && *r.SesReset > now+maxResetAhead {
		r.SesReset = nil
	}
	return r, true
}

func Skip(last *Row, r Row, now int64, minInterval int) bool {
	if last == nil {
		return false
	}
	if last.Wk != r.Wk || !int64PtrEq(last.WkReset, r.WkReset) {
		return false
	}
	if float64PtrEq(last.Ses, r.Ses) {
		return true
	}
	return now-last.T < int64(minInterval)
}

func intPtr(v any) *int64 {
	if f, ok := rb.Num(v); ok {
		i := int64(f)
		return &i
	}
	return nil
}

func floatPtr(v any) *float64 {
	if f, ok := rb.Num(v); ok {
		return &f
	}
	return nil
}

func sanePct(v float64) (float64, bool) {
	if v < 0 || v >= 10000 {
		return 0, false
	}
	return min(v, 100), true
}

func sanePctPtr(v any) *float64 {
	f, ok := rb.Num(v)
	if !ok {
		return nil
	}
	if p, sane := sanePct(f); sane {
		return &p
	}
	return nil
}

func sessionPtr(payload map[string]any) *string {
	if s, ok := payload["session_id"].(string); ok {
		return &s
	}
	return nil
}

func costPtr(payload map[string]any) *float64 {
	c, ok := payload["cost"].(map[string]any)
	if !ok {
		return nil
	}
	return floatPtr(c["total_cost_usd"])
}

func int64PtrEq(a, b *int64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func float64PtrEq(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
