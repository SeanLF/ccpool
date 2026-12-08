package statusline

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SeanLF/ccpool/internal/golden"
)

type fixture struct {
	Name    string            `json:"name"`
	Now     json.Number       `json:"now"`
	Env     map[string]string `json:"env"`
	Payload map[string]any    `json:"payload"`
}

var envKeys = []string{
	"NO_COLOR", "TERM", "CCPOOL_COLOR", "CCPOOL_BAR_COLOR", "CCPOOL_PACE_PROFILE",
	"CCPOOL_WORK_DAYS", "CCPOOL_WAKE_HOURS", "CCPOOL_PACE_FLOOR",
	"CCPOOL_PACE_WEIGHTS", "CCPOOL_PACE_HOUR_WEIGHTS", "USAGE_TIER", "CCPOOL_CONFIG",
}

func TestStatuslineConformance(t *testing.T) {
	time.Local = time.UTC
	t.Setenv("TZ", "UTC")

	root := repoRoot(t)

	fixtures := loadFixtures(t, filepath.Join(root, "conformance", "fixtures.json"))

	for _, fx := range fixtures {
		t.Run(fx.Name, func(t *testing.T) {
			applyEnv(t, fx.Env)

			dir := t.TempDir()
			t.Setenv("CCPOOL_HOME", dir)
			t.Setenv("CCPOOL_DB", filepath.Join(dir, "ccpool.db"))

			now, err := fx.Now.Int64()
			if err != nil {
				t.Fatalf("bad now %q: %v", fx.Now, err)
			}

			goRender := Render(fx.Payload, now)
			goCompact := RenderCompact(fx.Payload, now)

			golden.Assert(t, filepath.Join(root, "conformance", "golden", "statusline", fx.Name+".render.txt"), []byte(goRender))
			golden.Assert(t, filepath.Join(root, "conformance", "golden", "statusline", fx.Name+".compact.txt"), []byte(goCompact))
		})
	}
}

func loadFixtures(t *testing.T, path string) []fixture {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var fs []fixture
	if err := dec.Decode(&fs); err != nil {
		t.Fatalf("decode fixtures: %v", err)
	}
	return fs
}

func applyEnv(t *testing.T, env map[string]string) {
	t.Helper()
	for _, k := range envKeys {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	for k, v := range env {
		t.Setenv(k, v)
	}
	t.Setenv("CCPOOL_CONFIG", filepath.Join(t.TempDir(), "no-config.json"))
}

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("go.mod not found above %s", dir)
		}
		dir = parent
	}
}
