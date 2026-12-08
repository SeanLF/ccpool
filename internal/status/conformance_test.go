package status

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/SeanLF/ccpool/internal/golden"
	"github.com/SeanLF/ccpool/internal/store"
)

type readoutFixture struct {
	Name     string            `json:"name"`
	Now      json.Number       `json:"now"`
	Env      map[string]string `json:"env"`
	Snaps    []map[string]any  `json:"snaps"`
	Hist     string            `json:"hist"`
	DbUnbr   bool              `json:"db_unreadable"`
	CalibDPP *json.Number      `json:"calib_dpp"`
	Blocks   string            `json:"blocks"`
}

var readoutEnvKeys = []string{
	"CCPOOL_CHECK_SES_FULL", "CCPOOL_CHECK_SES_SOON_SECS", "CCPOOL_CHECK_WEEKLY_LOW",
	"CCPOOL_CHECK_STALE_SECS", "CCPOOL_PACE_MARGIN", "CCPOOL_COAST_SECS", "CCPOOL_CHECK_IDLE_WARN_H",
	"CCPOOL_CHECK_BURNDOWN_FORFEIT", "CCPOOL_STALE_SECS", "CCPOOL_CLOCK", "CCPOOL_CACHE_KEEP_SECS",
	"CCPOOL_HISTORY_KEEP_DAYS", "CCPOOL_HISTORY_WARN_MB", "CCPOOL_CALIB_TTL", "CCPOOL_RUNWAY_FAST",
	"CCPOOL_RUNWAY_SLOW", "CCPOOL_RUNWAY_MIN_DENSITY", "CCPOOL_PACE_PROFILE", "CCPOOL_WORK_DAYS",
	"CCPOOL_WAKE_HOURS", "CCPOOL_PACE_FLOOR", "CCPOOL_PACE_WEIGHTS", "CCPOOL_PACE_HOUR_WEIGHTS",
	"CCPOOL_CONFIG",
}

func TestStatusConformance(t *testing.T) {
	runReadoutConformance(t, "status", "status_fixtures.json", func(now int64) string {
		return strings.Join(Status(now), "\n") + "\n"
	})
}

func TestCheckConformance(t *testing.T) {
	runReadoutConformance(t, "check", "check_fixtures.json", func(now int64) string {
		lines, code := Report(now)
		return strconv.Itoa(code) + "\n" + strings.Join(lines, "\n")
	})
}

func runReadoutConformance(t *testing.T, which, fixturesFile string, goRender func(int64) string) {
	time.Local = time.UTC
	t.Setenv("TZ", "UTC")

	root := repoRoot(t)
	fakeCmd := "sh " + filepath.Join(root, "conformance", "fake-ccusage.sh")
	fixtures := loadReadoutFixtures(t, filepath.Join(root, "conformance", fixturesFile))

	for _, fx := range fixtures {
		t.Run(fx.Name, func(t *testing.T) {
			for _, k := range readoutEnvKeys {
				os.Unsetenv(k)
			}
			for k, v := range fx.Env {
				t.Setenv(k, v)
			}
			now, err := fx.Now.Int64()
			if err != nil {
				t.Fatalf("bad now %q: %v", fx.Now, err)
			}

			stageReadout(t, fx, fakeCmd)
			goOut := goRender(now)

			golden.Assert(t, filepath.Join(root, "conformance", "golden", "status", fx.Name+"."+which+".txt"), []byte(goOut))
		})
	}
}

func stageReadout(t *testing.T, fx readoutFixture, fakeCmd string) {
	t.Helper()
	inputDir := t.TempDir()

	dbPath := filepath.Join(inputDir, "ccpool.db")
	switch {
	case fx.DbUnbr:
		if err := os.MkdirAll(dbPath, 0o755); err != nil {
			t.Fatalf("stage unreadable db: %v", err)
		}
	default:
		var payloads [][]byte
		for _, s := range fx.Snaps {
			b, err := json.Marshal(s)
			if err != nil {
				t.Fatalf("marshal snap: %v", err)
			}
			payloads = append(payloads, b)
		}
		if len(payloads) > 0 {
			if err := store.SeedSnapshots(dbPath, payloads); err != nil {
				t.Fatalf("seed snapshots: %v", err)
			}
		}
		if fx.Hist != "" {
			if err := store.SeedHistoryJSONL(dbPath, fx.Hist); err != nil {
				t.Fatalf("seed history: %v", err)
			}
		}
	}

	blocksPath := filepath.Join(inputDir, "blocks.json")
	writeFile(t, blocksPath, fx.Blocks)

	if !fx.DbUnbr && fx.CalibDPP != nil {
		blob := `{"dpp":` + fx.CalibDPP.String() + `,"at":` + fx.Now.String() + `}`
		if err := store.SeedKV(dbPath, "calibration", []byte(blob)); err != nil {
			t.Fatalf("seed calib: %v", err)
		}
	}

	t.Setenv("CCPOOL_DB", dbPath)
	t.Setenv("CCPOOL_HOME", inputDir)
	t.Setenv("CCPOOL_CONFIG", filepath.Join(inputDir, "no-config.json"))
	t.Setenv("CCPOOL_CCUSAGE_CMD", fakeCmd)
	t.Setenv("CCUSAGE_FIXTURE", blocksPath)
}

func loadReadoutFixtures(t *testing.T, path string) []readoutFixture {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var fs []readoutFixture
	if err := dec.Decode(&fs); err != nil {
		t.Fatalf("decode fixtures: %v", err)
	}
	return fs
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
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
