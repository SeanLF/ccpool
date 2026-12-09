package status

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/store"
)

func TestRecoveryNudgeCheckDoesNotConsumeStatusClears(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "ccpool.db")
	t.Setenv("CCPOOL_HOME", dir)
	t.Setenv("CCPOOL_DB", dbPath)
	t.Setenv("CCPOOL_CONFIG", filepath.Join(dir, "no-config.json"))

	s, _ := store.Open()
	_ = s.AppendHistory(store.HistoryRow{T: 1, Wk: 1})
	_, _ = s.BackupIfStale(1000, 86400)
	s.Close()
	if err := os.WriteFile(dbPath, make([]byte, 100), 0o644); err != nil {
		t.Fatal(err)
	}
	h, _ := store.Open()
	h.Close()

	chk, _ := Report(1720000000)
	cj := strings.Join(chk, "\n")
	if !strings.Contains(cj, "corrupted and rebuilt") || !strings.Contains(cj, "ccpool status") {
		t.Fatalf("check should point at status, got:\n%s", cj)
	}

	if chk2, _ := Report(1720000000); !strings.Contains(strings.Join(chk2, "\n"), "corrupted and rebuilt") {
		t.Fatal("check must not consume the recovery notice")
	}

	sj := strings.Join(Status(1720000000), "\n")
	if !strings.Contains(sj, "history rows restored") || strings.Contains(sj, "No weekly pool data yet") {
		t.Fatalf("status should show the full recovery detail:\n%s", sj)
	}

	if chk3, _ := Report(1720000000); strings.Contains(strings.Join(chk3, "\n"), "corrupted and rebuilt") {
		t.Fatal("breadcrumb should clear after status shows it")
	}
}

func TestStatusUnreadableStoreIsNotFreshInstall(t *testing.T) {
	dir := t.TempDir()
	dbDir := filepath.Join(dir, "ccpool.db")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CCPOOL_HOME", dir)
	t.Setenv("CCPOOL_DB", dbDir)
	t.Setenv("CCPOOL_CONFIG", filepath.Join(dir, "no-config.json"))

	joined := strings.Join(Status(1720000000), "\n")
	if strings.Contains(joined, "No weekly pool data yet") {
		t.Errorf("unreadable store showed the fresh-install message:\n%s", joined)
	}
	if !strings.Contains(joined, "usage database") {
		t.Errorf("unreadable store not named in output:\n%s", joined)
	}
}

func TestAbsentOrCorrupt(t *testing.T) {
	cases := []struct {
		st   store.ReadState
		want string
	}{
		{store.StateOK, "No usage updates yet"},
		{store.StateTransient, "busy or out of reach"},
		{store.StateCorrupt, "database is corrupt"},
	}
	for _, c := range cases {
		if got := absentOrCorrupt(c.st); !strings.Contains(got, c.want) {
			t.Errorf("absentOrCorrupt(%v) = %q, want to contain %q", c.st, got, c.want)
		}
	}
}

func TestWeeklyLinesHistStateBurnMessage(t *testing.T) {
	const now = 1720000000
	wk := pool.Window{Used: 50, Reset: now + 3*86400}
	cases := []struct {
		st   store.ReadState
		want string
	}{
		{store.StateCorrupt, "history is unreadable"},
		{store.StateTransient, "could not read the history"},
		{store.StateOK, ""},
	}
	for _, c := range cases {
		var lines []string
		weeklyLines(&lines, wk, true, nil, c.st, now)
		joined := strings.Join(lines, "\n")
		if c.want == "" {
			if strings.Contains(joined, "rate:") {
				t.Errorf("histState=%v: unexpected burn line in %q", c.st, joined)
			}
			continue
		}
		if !strings.Contains(joined, c.want) {
			t.Errorf("histState=%v: got %q, want to contain %q", c.st, joined, c.want)
		}
	}
}

func TestSessionLimitedWithoutWeeklyDataDoesNotClaimRoom(t *testing.T) {
	const now = 1720000000
	ses := pool.Window{Used: 95, Reset: now + 3600}
	got := verdict(ses, true, true, pool.Window{}, false, false, false, now)
	if !strings.HasPrefix(got, "SESSION-LIMITED") || strings.Contains(got, "room") || !strings.Contains(got, "weekly pool is unknown") {
		t.Errorf("verdict = %q, want SESSION-LIMITED that says the weekly pool is unknown", got)
	}
}
