package store_test

import (
	"path/filepath"
	"testing"

	"github.com/SeanLF/ccpool/internal/store"
)

func TestLoadSnapshotsFromStore(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "ccpool.db")
	t.Setenv("CCPOOL_HOME", dir)
	t.Setenv("CCPOOL_DB", dbPath)

	payloads := [][]byte{
		[]byte(`{"session_id":"s1","captured_at":1719999990,"rate_limits":{"seven_day":{"used_percentage":50,"resets_at":1720300000}}}`),
		[]byte(`{"session_id":"s2","captured_at":1719999995,"rate_limits":{"seven_day":{"used_percentage":62,"resets_at":1720300000}}}`),
	}
	if err := store.SeedSnapshots(dbPath, payloads); err != nil {
		t.Fatalf("seed: %v", err)
	}
	s, st := store.Open()
	if st != store.StateOK || s == nil {
		t.Fatalf("open = %v", st)
	}
	defer s.Close()
	if snaps := store.LoadSnapshots(s); len(snaps) != 2 {
		t.Fatalf("LoadSnapshots = %d rows, want 2", len(snaps))
	}
}

func TestLoadSnapshotsEmptyStore(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CCPOOL_HOME", dir)
	t.Setenv("CCPOOL_DB", filepath.Join(dir, "ccpool.db"))
	s, st := store.Open()
	if st != store.StateOK || s == nil {
		t.Fatalf("open = %v", st)
	}
	defer s.Close()
	if snaps := store.LoadSnapshots(s); len(snaps) != 0 {
		t.Fatalf("LoadSnapshots on empty store = %d, want 0", len(snaps))
	}
	if snaps := store.LoadSnapshots(nil); len(snaps) != 0 {
		t.Fatalf("LoadSnapshots(nil) = %d, want 0 (fail open)", len(snaps))
	}
}
