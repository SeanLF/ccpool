package statusline

import (
	"github.com/SeanLF/ccpool/internal/calib"
	"github.com/SeanLF/ccpool/internal/history"
	"github.com/SeanLF/ccpool/internal/settings"
	"github.com/SeanLF/ccpool/internal/store"
)

func prepareHistory(s *store.Store, payload map[string]any, now int64) (store.HistoryRow, bool) {
	row, ok := history.Build(payload, now)
	if !ok {
		return store.HistoryRow{}, false
	}
	if cc, ok := calib.CachedCumulativeCost(s); ok {
		row.CcusageCost = &cc
	}
	last, st := s.LastSessionRow(row.Session)
	if st != store.StateOK {
		return store.HistoryRow(row), false
	}
	var lastRow *history.Row
	if last != nil {
		r := history.Row(*last)
		lastRow = &r
	}
	return store.HistoryRow(row), !history.Skip(lastRow, row, now, settings.HistoryMinInterval())
}
