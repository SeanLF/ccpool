package store

import (
	"fmt"
	"strings"

	"github.com/SeanLF/ccpool/internal/rb"
)

func HistoryRowFromJSONL(line string) (HistoryRow, bool) {
	m := rb.ParseObject([]byte(line))
	if m == nil {
		return HistoryRow{}, false
	}
	t, okT := rb.Num(m["t"])
	wk, okWk := rb.Num(m["wk"])
	if !okT || !okWk {
		return HistoryRow{}, false
	}
	if s, _ := m["session"].(string); s == "bench" {
		return HistoryRow{}, false
	}
	if wr, ok := rb.Num(m["wk_reset"]); ok && int64(wr) == 9999999999 {
		return HistoryRow{}, false
	}
	return HistoryRow{
		T:        int64(t),
		Wk:       wk,
		WkReset:  jsonlIntPtr(m["wk_reset"]),
		Ses:      jsonlFloatPtr(m["ses"]),
		SesReset: jsonlIntPtr(m["ses_reset"]),
		Cost:     jsonlFloatPtr(m["cost"]),
		Session:  jsonlStrPtr(m["session"]),
	}, true
}

func SeedHistoryJSONL(dbPath, jsonl string) error {
	s, st := openAt(dbPath)
	if st != StateOK || s == nil {
		return fmt.Errorf("seed: open %s: state %v", dbPath, st)
	}
	defer s.Close()
	for line := range strings.SplitSeq(jsonl, "\n") {
		row, ok := HistoryRowFromJSONL(line)
		if !ok {
			continue
		}
		if err := s.AppendHistory(row); err != nil {
			return err
		}
	}
	return nil
}

func SeedSnapshots(dbPath string, payloads [][]byte) error {
	s, st := openAt(dbPath)
	if st != StateOK || s == nil {
		return fmt.Errorf("seed: open %s: state %v", dbPath, st)
	}
	defer s.Close()
	for i, p := range payloads {
		session := fmt.Sprintf("seed-%d", i)
		capturedAt := int64(i)
		if m := rb.ParseObject(p); m != nil {
			if sid, ok := m["session_id"].(string); ok && sid != "" {
				session = sid
			}
			if c, ok := rb.Num(m["captured_at"]); ok {
				capturedAt = int64(c)
			}
		}
		if err := s.PutSnapshot(session, capturedAt, p); err != nil {
			return err
		}
	}
	return nil
}

func SeedKV(dbPath, key string, value []byte) error {
	s, st := openAt(dbPath)
	if st != StateOK || s == nil {
		return fmt.Errorf("seed: open %s: state %v", dbPath, st)
	}
	defer s.Close()
	return s.PutKV(key, value, 0)
}

func jsonlIntPtr(v any) *int64 {
	if f, ok := rb.Num(v); ok {
		i := int64(f)
		return &i
	}
	return nil
}

func jsonlFloatPtr(v any) *float64 {
	if f, ok := rb.Num(v); ok {
		return &f
	}
	return nil
}

func jsonlStrPtr(v any) *string {
	if s, ok := v.(string); ok {
		return &s
	}
	return nil
}
