package initcmd

import (
	"github.com/SeanLF/ccpool/internal/store"
)

func PruneHistory(s *store.Store, now int64, keepDays float64) (int, error) {
	if s == nil || keepDays <= 0 {
		return 0, nil
	}
	n, err := s.PruneHistory(now - int64(keepDays*86400))
	if err != nil {
		return 0, nil
	}
	return int(n), nil
}
