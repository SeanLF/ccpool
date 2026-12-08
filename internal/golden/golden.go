package golden

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

var update = os.Getenv("CCPOOL_UPDATE_GOLDEN") == "1"

func Assert(t *testing.T, path string, got []byte) {
	t.Helper()
	if update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("golden mkdir: %v", err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatalf("golden write: %v", err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("golden %s missing (seed it with CCPOOL_UPDATE_GOLDEN=1): %v", path, err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("golden mismatch %s\n got:  %q\n want: %q", path, got, want)
	}
}
