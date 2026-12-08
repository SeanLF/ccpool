package statusline

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiagCapsAndStructures(t *testing.T) {
	path := filepath.Join(t.TempDir(), "statusline.log")
	t.Setenv("CCPOOL_STATUSLINE_LOG", path)

	for range maxLogLines + 50 {
		diag.Warn("segment schema mismatch", "field", "seven_day", "got", "float64")
	}

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("log not written: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if len(lines) != maxLogLines {
		t.Fatalf("log has %d lines, want the cap of %d", len(lines), maxLogLines)
	}
	last := lines[len(lines)-1]
	for _, want := range []string{"level=WARN", "segment schema mismatch", "field=seven_day", "got=float64"} {
		if !strings.Contains(last, want) {
			t.Errorf("last record missing %q: %s", want, last)
		}
	}
}
