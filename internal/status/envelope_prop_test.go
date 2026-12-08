package status

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/SeanLF/ccpool/internal/burn"
	"github.com/SeanLF/ccpool/internal/store"
	"pgregory.net/rapid"
)

type envPropRow struct {
	t        int64
	wk       float64
	wkReset  *int64
	ses      float64
	sesReset *int64
}

func TestEnvelopesMatchBurnSpec(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CCPOOL_HOME", dir)
	t.Setenv("CCPOOL_CONFIG", filepath.Join(dir, "no-config.json"))
	t.Setenv("CCPOOL_DB", "")
	iter := 0

	rapid.Check(t, func(rt *rapid.T) {
		const now = int64(1_800_000_000)
		base := rapid.Int64Range(1_000_000, 2_000_000).Draw(rt, "base")
		n := rapid.IntRange(0, 40).Draw(rt, "n")
		offsets := []int64{0, -100, -299, -301, -5000}

		reset := func(label string) *int64 {
			k := rapid.IntRange(-1, len(offsets)-1).Draw(rt, label)
			if k < 0 {
				return nil
			}
			v := base + offsets[k]
			return &v
		}

		rows := make([]envPropRow, n)
		tt := now - 14*86400 + rapid.Int64Range(1, 3600).Draw(rt, "t0")
		for i := range rows {
			tt += rapid.Int64Range(0, 86400).Draw(rt, "dt")
			tt = min(tt, now)
			rows[i] = envPropRow{
				t:        tt,
				wk:       float64(rapid.IntRange(0, 200).Draw(rt, "wk")) / 2,
				wkReset:  reset("wkReset"),
				ses:      float64(rapid.IntRange(0, 200).Draw(rt, "ses")) / 2,
				sesReset: reset("sesReset"),
			}
		}

		var jsonl strings.Builder
		for _, r := range rows {
			fmt.Fprintf(&jsonl, `{"t":%d,"wk":%s,"ses":%s`, r.t,
				strconv.FormatFloat(r.wk, 'f', -1, 64), strconv.FormatFloat(r.ses, 'f', -1, 64))
			if r.wkReset != nil {
				fmt.Fprintf(&jsonl, `,"wk_reset":%d`, *r.wkReset)
			}
			if r.sesReset != nil {
				fmt.Fprintf(&jsonl, `,"ses_reset":%d`, *r.sesReset)
			}
			jsonl.WriteString("}\n")
		}

		iter++
		dbPath := filepath.Join(dir, fmt.Sprintf("env-%d.db", iter))
		os.Setenv("CCPOOL_DB", dbPath)
		if err := store.SeedHistoryJSONL(dbPath, jsonl.String()); err != nil {
			rt.Fatal(err)
		}
		s, st := store.Open()
		if st != store.StateOK || s == nil {
			rt.Fatalf("open: state %v", st)
		}
		defer s.Close()

		for _, c := range []struct {
			name, field, resetField string
			value                   func(envPropRow) float64
			reset                   func(envPropRow) *int64
			got                     func(*store.Store, int64) ([]burn.Entry, store.ReadState)
		}{
			{"weekly", "wk", "wk_reset", func(r envPropRow) float64 { return r.wk }, func(r envPropRow) *int64 { return r.wkReset }, weeklyEnvelope},
			{"five-hour", "ses", "ses_reset", func(r envPropRow) float64 { return r.ses }, func(r envPropRow) *int64 { return r.sesReset }, fiveHourEnvelope},
		} {
			entries := make([]burn.Entry, 0, len(rows))
			for _, r := range rows {
				e := burn.Entry{"t": r.t, c.field: c.value(r)}
				if rs := c.reset(r); rs != nil {
					e[c.resetField] = *rs
				}
				entries = append(entries, e)
			}
			want := burn.Envelope(entries, c.field, c.resetField)
			got, gst := c.got(s, now)
			if gst != store.StateOK {
				rt.Fatalf("%s: read state %v", c.name, gst)
			}
			if len(got) != len(want) {
				rt.Fatalf("%s: %d rows, want %d\nrows=%+v\ngot=%v\nwant=%v", c.name, len(got), len(want), rows, got, want)
			}
			for i := range want {
				for _, k := range []string{"t", c.field, c.resetField} {
					gv, gok := got[i][k]
					wv, wok := want[i][k]
					if gok != wok || (gok && fmt.Sprint(toF(gv)) != fmt.Sprint(toF(wv))) {
						rt.Fatalf("%s[%d].%s = %v (present %v), want %v (present %v)\nrows=%+v", c.name, i, k, gv, gok, wv, wok, rows)
					}
				}
			}
		}
	})
}

func toF(v any) float64 {
	switch n := v.(type) {
	case int64:
		return float64(n)
	case float64:
		return n
	}
	return -1
}
