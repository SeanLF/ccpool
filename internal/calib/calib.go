package calib

import (
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/store"
)

const calibKey = "calibration"

func ReadCache(s *store.Store) map[string]any {
	if s == nil {
		return nil
	}
	b, ok, _ := s.GetKV(calibKey)
	if !ok {
		return nil
	}

	return rb.ParseObject(b)
}
