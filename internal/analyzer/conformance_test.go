package analyzer

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/SeanLF/ccpool/internal/golden"
)

type fileSpec struct {
	Lines []json.RawMessage `json:"lines"`
	Mtime *json.Number      `json:"mtime"`
}

type reviewFixture struct {
	Name  string              `json:"name"`
	Now   json.Number         `json:"now"`
	Args  []string            `json:"args"`
	Env   map[string]string   `json:"env"`
	Files map[string]fileSpec `json:"files"`
}

var envKeys = []string{"CCPOOL_PROJECTS", "CCPOOL_LOW_OUTPUT"}

func TestReviewConformance(t *testing.T) {
	time.Local = time.UTC
	t.Setenv("TZ", "UTC")

	root := repoRoot(t)
	fixtures := loadReviewFixtures(t, filepath.Join(root, "conformance", "review_fixtures.json"))

	for _, fx := range fixtures {
		t.Run(fx.Name, func(t *testing.T) {
			for _, k := range envKeys {
				t.Setenv(k, "")
				os.Unsetenv(k)
			}
			for k, v := range fx.Env {
				t.Setenv(k, v)
			}
			now, err := fx.Now.Int64()
			if err != nil {
				t.Fatalf("bad now %q: %v", fx.Now, err)
			}

			goProjects := t.TempDir()
			t.Setenv("CCPOOL_PROJECTS", goProjects)
			stageFiles(t, goProjects, fx, now)
			goOut := RenderCommand(fx.Args, now)

			golden.Assert(t, filepath.Join(root, "conformance", "golden", "analyzer", fx.Name+".txt"), []byte(goOut))
		})
	}
}

func stageFiles(t *testing.T, base string, fx reviewFixture, now int64) {
	t.Helper()
	for rel, spec := range fx.Files {
		path := filepath.Join(base, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", path, err)
		}
		var b bytes.Buffer
		for _, line := range spec.Lines {
			b.Write(line)
			b.WriteByte('\n')
		}
		if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
		mt := now
		if spec.Mtime != nil {
			if v, err := spec.Mtime.Int64(); err == nil {
				mt = v
			}
		}
		tm := time.Unix(mt, 0)
		if err := os.Chtimes(path, tm, tm); err != nil {
			t.Fatalf("chtimes %s: %v", path, err)
		}
	}
}

func loadReviewFixtures(t *testing.T, path string) []reviewFixture {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixtures: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var fs []reviewFixture
	if err := dec.Decode(&fs); err != nil {
		t.Fatalf("decode fixtures: %v", err)
	}
	return fs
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
