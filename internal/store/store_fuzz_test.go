package store_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/SeanLF/ccpool/internal/store"
)

func FuzzOpenGarbageDB(f *testing.F) {
	seeds := [][]byte{
		[]byte("this is not a sqlite file"),
		[]byte("SQLite format 3\x00"),
		{0x53, 0x51, 0x4c, 0x69, 0x74, 0x65},
		{},
		[]byte("\x00\x00\x00\x00"),
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, raw []byte) {
		dbPath := filepath.Join(t.TempDir(), "ccpool.db")
		if err := os.WriteFile(dbPath, raw, 0o644); err != nil {
			t.Skip()
		}
		t.Setenv("CCPOOL_DB", dbPath)

		s, st := store.Open()
		switch st {
		case store.StateOK:
			if s == nil {
				t.Fatal("StateOK with a nil store")
			}

			if _, rst := s.Snapshots(); rst != store.StateOK {
				t.Fatalf("healed DB Snapshots state = %v", rst)
			}
			s.Close()
		case store.StateCorrupt, store.StateTransient:
			if s != nil {
				t.Fatalf("non-OK state %v returned a non-nil store", st)
				s.Close()
			}
		default:
			t.Fatalf("Open returned an unknown ReadState %v", st)
		}
	})
}

func FuzzSnapshotPayload(f *testing.F) {
	seeds := []string{
		`{"session_id":"s1","captured_at":1720000000,"rate_limits":{"seven_day":{"used_percentage":50}}}`,
		`{"captured_at":"not-a-number"}`,
		`[1,2,3]`, `"just a string"`, `null`, ``, `{`, `{"a":`,
		`{"captured_at":1e400}`,
	}
	for _, s := range seeds {
		f.Add(s)
	}

	f.Fuzz(func(t *testing.T, payload string) {
		t.Setenv("CCPOOL_DB", filepath.Join(t.TempDir(), "ccpool.db"))
		s, st := store.Open()
		if st != store.StateOK || s == nil {
			t.Skip()
		}
		defer s.Close()
		if err := s.PutSnapshot("s1", 1720000000, []byte(payload)); err != nil {
			t.Skip()
		}
		if _, rst := s.Snapshots(); rst != store.StateOK {
			t.Fatalf("Snapshots state = %v on payload %q", rst, payload)
		}
	})
}
