package initcmd

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/SeanLF/ccpool/internal/golden"
	"github.com/SeanLF/ccpool/internal/store"
)

type initFixture struct {
	Name     string            `json:"name"`
	Now      json.Number       `json:"now"`
	Argv     []string          `json:"argv"`
	Env      map[string]string `json:"env"`
	Kind     string            `json:"kind"`
	Settings *string           `json:"settings"`
	Dangling bool              `json:"dangling"`
}

var initEnvKeys = []string{"CCPOOL_CCUSAGE_CMD", "CCPOOL_SETTINGS", "CCPOOL_HOME", "CCPOOL_DB", "CCPOOL_SKILLS_DIR"}

func TestInitConformance(t *testing.T) {
	time.Local = time.UTC
	t.Setenv("TZ", "UTC")

	root := repoRoot(t)

	prev := launcherOverride
	launcherOverride = filepath.Join(root, "bin", "ccpool")
	t.Cleanup(func() { launcherOverride = prev })

	for _, fx := range loadInitFixtures(t, filepath.Join(root, "conformance", "init_fixtures.json")) {
		t.Run(fx.Name, func(t *testing.T) {
			for _, k := range initEnvKeys {
				os.Unsetenv(k)
			}
			for k, v := range fx.Env {
				t.Setenv(k, v)
			}

			dir := t.TempDir()
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				dir = real
			}
			settingsPath := filepath.Join(dir, "settings.json")
			t.Setenv("CCPOOL_SETTINGS", settingsPath)

			t.Setenv("CCPOOL_HOME", dir)
			t.Setenv("CCPOOL_DB", filepath.Join(dir, "ccpool.db"))

			t.Setenv("CCPOOL_SKILLS_DIR", filepath.Join(dir, "skills"))

			now, err := fx.Now.Int64()
			if err != nil {
				t.Fatalf("bad now: %v", err)
			}

			stageFixture(t, fx, dir, settingsPath)
			goOut, goCode := captureStdout(func() error { return Run(fx.Argv, now) })
			goSym, goExists, goBody := inspect(settingsPath)

			golden.Assert(t, filepath.Join(root, "conformance", "golden", "initcmd", fx.Name+".init.txt"),
				normInitPaths(initEnvelope(goOut, goCode, goSym, goExists, goBody), dir, launcherOverride))
		})
	}
}

func stageFixture(t *testing.T, fx initFixture, dir, settingsPath string) {
	t.Helper()
	switch fx.Kind {
	case "fresh":

	case "regular":
		if err := os.WriteFile(settingsPath, []byte(deref(fx.Settings)), 0o644); err != nil {
			t.Fatalf("stage regular: %v", err)
		}
	case "symlink":
		target := filepath.Join(dir, "target.json")
		if fx.Dangling {
			target = filepath.Join(dir, "no-such-target.json")
		} else if err := os.WriteFile(target, []byte(deref(fx.Settings)), 0o644); err != nil {
			t.Fatalf("stage symlink target: %v", err)
		}
		if err := os.Symlink(target, settingsPath); err != nil {
			t.Fatalf("stage symlink: %v", err)
		}
	default:
		t.Fatalf("unknown fixture kind %q", fx.Kind)
	}
}

func inspect(path string) (isSymlink, exists bool, body []byte) {
	if fi, err := os.Lstat(path); err == nil {
		isSymlink = fi.Mode()&os.ModeSymlink != 0
	}
	if _, err := os.Stat(path); err == nil {
		exists = true
		body, _ = os.ReadFile(path)
	}
	return isSymlink, exists, body
}

func captureStdout(fn func() error) (string, int) {
	r, w, _ := os.Pipe()
	old := os.Stdout
	os.Stdout = w
	err := fn()
	_ = w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	code := 0
	if err != nil {
		code = 1
	}
	return buf.String(), code
}

func loadInitFixtures(t *testing.T, path string) []initFixture {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var fs []initFixture
	if err := dec.Decode(&fs); err != nil {
		t.Fatalf("decode fixtures: %v", err)
	}
	return fs
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

type pruneFixture struct {
	Name     string      `json:"name"`
	Now      json.Number `json:"now"`
	KeepDays string      `json:"keep_days"`
	Hist     string      `json:"hist"`
}

func TestPruneHistoryConformance(t *testing.T) {
	root := repoRoot(t)

	for _, fx := range loadPruneFixtures(t, filepath.Join(root, "conformance", "init_prune_fixtures.json")) {
		t.Run(fx.Name, func(t *testing.T) {
			os.Unsetenv("CCPOOL_HISTORY_KEEP_DAYS")
			t.Setenv("CCPOOL_HISTORY_KEEP_DAYS", fx.KeepDays)

			now, err := fx.Now.Int64()
			if err != nil {
				t.Fatalf("bad now: %v", err)
			}
			keepDays, err := fx.parseKeepDays()
			if err != nil {
				t.Fatalf("bad keep_days: %v", err)
			}

			dir := t.TempDir()
			dbPath := filepath.Join(dir, "ccpool.db")
			t.Setenv("CCPOOL_DB", dbPath)
			t.Setenv("CCPOOL_HOME", dir)
			if err := store.SeedHistoryJSONL(dbPath, fx.Hist); err != nil {
				t.Fatalf("seed history: %v", err)
			}

			cutoff := now - int64(keepDays*86400)
			before := countHist(t, dbPath, nil)
			wantRemoved := 0
			if keepDays > 0 {
				wantRemoved = countHist(t, dbPath, &cutoff)
			}

			s, st := store.Open()
			if st != store.StateOK || s == nil {
				t.Fatalf("open = %v", st)
			}
			removed, err := PruneHistory(s, now, keepDays)
			s.Close()
			if err != nil {
				t.Fatalf("PruneHistory: %v", err)
			}
			if removed != wantRemoved {
				t.Fatalf("removed = %d, want %d", removed, wantRemoved)
			}
			if after := countHist(t, dbPath, nil); after != before-wantRemoved {
				t.Fatalf("after prune %d rows, want %d", after, before-wantRemoved)
			}
			if keepDays > 0 {
				if below := countHist(t, dbPath, &cutoff); below != 0 {
					t.Fatalf("%d rows below cutoff still present", below)
				}
			}
		})
	}
}

func countHist(t *testing.T, dbPath string, below *int64) int {
	t.Helper()
	d, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer d.Close()
	q := "SELECT count(*) FROM history"
	var args []any
	if below != nil {
		q += " WHERE t < ?"
		args = append(args, *below)
	}
	var n int
	if err := d.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

func (fx pruneFixture) parseKeepDays() (float64, error) {
	var f float64
	if err := json.Unmarshal([]byte(fx.KeepDays), &f); err != nil {
		return 0, err
	}
	return f, nil
}

func loadPruneFixtures(t *testing.T, path string) []pruneFixture {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var fs []pruneFixture
	if err := dec.Decode(&fs); err != nil {
		t.Fatalf("decode fixtures: %v", err)
	}
	return fs
}

func initEnvelope(out string, code int, isSymlink, exists bool, body []byte) []byte {
	var buf bytes.Buffer
	buf.WriteString(out)
	buf.WriteByte(0)
	buf.WriteString(strconv.Itoa(code))
	buf.WriteByte(0)
	buf.WriteString(bit(isSymlink))
	buf.WriteByte(0)
	buf.WriteString(bit(exists))
	buf.WriteByte(0)
	buf.Write(body)
	return buf.Bytes()
}

func bit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func normInitPaths(b []byte, dir, launcher string) []byte {
	if launcher != "" {
		b = bytes.ReplaceAll(b, []byte(launcher), []byte("<CCPOOL>"))
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil && real != dir {
		b = bytes.ReplaceAll(b, []byte(real), []byte("<DIR>"))
	}
	return bytes.ReplaceAll(b, []byte(dir), []byte("<DIR>"))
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
