package status

import (
	"github.com/SeanLF/ccpool/internal/burn"
	"github.com/SeanLF/ccpool/internal/store"
)

func weeklyEnvelope(s *store.Store, now int64) ([]burn.Entry, store.ReadState) {
	rows, st := s.EnvelopeWeekly(now)
	if st != store.StateOK {
		return nil, st
	}
	return envRowsToEntries(rows, "wk", "wk_reset"), store.StateOK
}

func fiveHourEnvelope(s *store.Store, now int64) ([]burn.Entry, store.ReadState) {
	rows, st := s.EnvelopeFiveHour(now)
	if st != store.StateOK {
		return nil, st
	}
	return envRowsToEntries(rows, "ses", "ses_reset"), store.StateOK
}

func envRowsToEntries(rows []store.EnvRow, field, resetField string) []burn.Entry {
	out := make([]burn.Entry, 0, len(rows))
	for _, r := range rows {
		e := burn.Entry{"t": r.T, field: r.Value}
		if r.Reset.Valid {
			e[resetField] = r.Reset.Int64
		}
		out = append(out, e)
	}
	return out
}
