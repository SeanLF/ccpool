package status

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/store"
)

func TestCutoverGuard(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CCPOOL_HOME", dir)
	t.Setenv("CCPOOL_DB", filepath.Join(dir, "ccpool.db"))
	legacy := filepath.Join(dir, "rate-limit-history.jsonl")

	open := func() *store.Store {
		t.Helper()
		s, st := store.Open()
		if st != store.StateOK || s == nil {
			t.Fatalf("open = %v", st)
		}
		return s
	}

	s := open()
	if _, ok := cutoverGuard(s); ok {
		t.Fatal("guard fired on a fresh install (no legacy file)")
	}
	s.Close()

	if err := os.WriteFile(legacy, []byte(`{"t":1,"wk":5}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s = open()
	g, ok := cutoverGuard(s)
	if !ok || !strings.Contains(g, "database is empty") {
		t.Fatalf("guard = %q ok=%v, want the not-imported warning", g, ok)
	}

	reset := int64(100)
	if err := s.AppendHistory(store.HistoryRow{T: 1, Wk: 5, WkReset: &reset}); err != nil {
		t.Fatal(err)
	}
	if _, ok := cutoverGuard(s); ok {
		t.Fatal("guard fired after history was imported")
	}
	s.Close()
}

func TestWeeklyBurnMessageByState(t *testing.T) {
	t.Setenv("CCPOOL_HOME", t.TempDir())
	now := int64(1_700_000_000)
	wk := pool.Window{Used: 50, Reset: now + 3*86400}

	for _, tc := range []struct {
		state store.ReadState
		want  string
	}{
		{store.StateOK, ""},
		{store.StateCorrupt, "history is unreadable"},
		{store.StateTransient, "could not read the history"},
	} {
		var lines []string
		weeklyLines(&lines, wk, true, nil, tc.state, now)
		joined := strings.Join(lines, "\n")
		switch {
		case tc.want == "" && strings.Contains(joined, "the history"):
			t.Fatalf("StateOK should emit no history line, got:\n%s", joined)
		case tc.want != "" && !strings.Contains(joined, tc.want):
			t.Fatalf("state %v: want %q in:\n%s", tc.state, tc.want, joined)
		}
	}
}
