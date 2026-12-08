package main

import (
	"bytes"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

func TestParseNameStatus(t *testing.T) {
	got := parseNameStatus("A\x00a/x_test.go\x00M\x00café.go\x00D\x00old.go\x00")
	want := []Change{{"A", "a/x_test.go"}, {"M", "café.go"}, {"D", "old.go"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := parseNameStatus(""); len(got) != 0 {
		t.Errorf("empty diff gave %v", got)
	}

	if got := parseNameStatus("A\x00"); len(got) != 0 {
		t.Errorf("dangling status gave %v", got)
	}
}

func TestKeptDropsDeletions(t *testing.T) {
	got := kept([]Change{{"A", "a"}, {"D", "b"}, {"M", "c"}, {"T", "d"}})
	want := []Change{{"A", "a"}, {"M", "c"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestTestFilesAndOverlay(t *testing.T) {
	cs := []Change{
		{"A", "internal/rb/x_test.go"},
		{"M", "main_test.go"},
		{"M", "internal/rb/x.go"},
		{"A", "internal/pool/testdata/in.json"},
		{"M", "testdata/top.txt"},
		{"M", "conformance/golden/check.txt"},
		{"M", "docs/conformance/notes.md"},
		{"M", "internal/rb/testdata_helper.go"},
	}
	if got, want := testFilesOf(cs), []string{"internal/rb/x_test.go", "main_test.go"}; !reflect.DeepEqual(got, want) {
		t.Errorf("tests: got %v, want %v", got, want)
	}
	want := []string{
		"internal/rb/x_test.go",
		"main_test.go",
		"internal/pool/testdata/in.json",
		"testdata/top.txt",
		"conformance/golden/check.txt",
	}
	if got := overlayOf(cs); !reflect.DeepEqual(got, want) {
		t.Errorf("overlay: got %v, want %v", got, want)
	}
}

func TestPackageDirs(t *testing.T) {
	got := packageDirs([]string{"internal/rb/b_test.go", "main_test.go", "internal/rb/a_test.go", "internal/pool/p_test.go"})
	want := []string{".", "./internal/pool", "./internal/rb"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestClassify(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		out  string
		want Verdict
		ok   bool
	}{
		{"pass", 0, "ok  \tpkg\t0.1s\n", PassedOnMain, true},
		{"failed assertion", 1, "--- FAIL: TestX (0.00s)\n    x_test.go:9: boom\nFAIL\n", Proved, true},
		{"failed assertion after pass noise", 1, "ok  \ta\n--- FAIL: TestY (0.00s)\nFAIL\tb\t0.1s\n", Proved, true},
		{"build failed", 1, "# pkg [pkg.test]\nx_test.go:5: undefined: New\nFAIL\tpkg [build failed]\n", ProvedBuild, true},
		{"setup failed", 1, "FAIL\tpkg [setup failed]\n", ProvedBuild, true},
		{"assertion wins over build", 1, "--- FAIL: TestX\nFAIL\tother [build failed]\n", Proved, true},
		{"indented subtest line only is not a failure line", 1, "    --- FAIL: TestX/sub\n", "", false},
		{"panic without a failed line", 2, "panic: boom\nFAIL\tpkg\t0.1s\n", "", false},
		{"killed", -1, "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := classify(tc.code, tc.out)
			if got != tc.want || ok != tc.ok {
				t.Errorf("got (%q, %v), want (%q, %v)", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestExitCode(t *testing.T) {
	for v, want := range map[Verdict]int{Proved: 0, ProvedBuild: 0, NoNewTests: 0, Skipped: 0, PassedOnMain: 1} {
		if got := v.ExitCode(); got != want {
			t.Errorf("%q: got %d, want %d", v, got, want)
		}
	}
}

func TestHasReason(t *testing.T) {
	for log, want := range map[string]bool{
		"feat: x\n\nNO_FAILFIRST=1: pure refactor\n": true,
		"NO_FAILFIRST=1:\n":                          false,
		"NO_FAILFIRST=1: \t\n":                       false,
		"mentions NO_FAILFIRST=1: inline\n":          false,
		"":                                           false,
	} {
		if got := hasReason(log); got != want {
			t.Errorf("hasReason(%q) = %v, want %v", log, got, want)
		}
	}
}

func isolateGit(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "GIT_") {
			if err := os.Unsetenv(k); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Setenv(k, v) })
		}
	}
}

func TestRunSkipNeedsReasonInBranchCommits(t *testing.T) {
	isolateGit(t)
	dir := t.TempDir()
	sh := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	sh("init", "-q", "-b", "main")
	sh("commit", "-q", "--allow-empty", "-m", "root")
	sh("switch", "-q", "-c", "b")
	sh("commit", "-q", "--allow-empty", "-m", "refactor: no reason given")
	t.Chdir(dir)
	skip := func(k string) string {
		if k == "NO_FAILFIRST" {
			return "1"
		}
		return ""
	}

	var out, errb bytes.Buffer
	if code := run([]string{"b"}, skip, &out, &errb); code != 2 || !strings.Contains(out.String(), "needs a line") {
		t.Errorf("without a reason: code %d, stdout %q", code, out.String())
	}

	sh("commit", "-q", "--allow-empty", "-m", "refactor: y\n\nNO_FAILFIRST=1: comments only")
	out.Reset()
	if code := run([]string{"b"}, skip, &out, &errb); code != 0 || out.String() != "fails-first: skipped (NO_FAILFIRST=1)\n" {
		t.Errorf("with a reason: code %d, stdout %q", code, out.String())
	}
}

func TestRunUsage(t *testing.T) {
	var out, errb bytes.Buffer
	code := run(nil, func(string) string { return "" }, &out, &errb)
	if code != 2 || !strings.HasPrefix(out.String(), "fails-first: error:") {
		t.Errorf("code %d, stdout %q", code, out.String())
	}
}

func TestTargets(t *testing.T) {
	cases := []struct {
		name  string
		paths []string
		want  []string
		ok    bool
	}{
		{"no tests or fixtures", []string{"internal/pool/pool.go"}, nil, false},
		{"tests pick their packages", []string{"internal/pool/rules_test.go", "internal/pool/pool.go"}, []string{"./internal/pool"}, true},
		{"golden only runs everything", []string{"conformance/golden/statusline/x.render.txt"}, []string{"./..."}, true},
		{"fixture json runs everything", []string{"conformance/check_fixtures.json", "internal/status/check.go"}, []string{"./..."}, true},
		{"testdata script runs everything", []string{"testdata/script/config.txtar"}, []string{"./..."}, true},
	}
	for _, c := range cases {
		var cs []Change
		for _, p := range c.paths {
			cs = append(cs, Change{Path: p})
		}
		got, ok := targets(cs)
		if ok != c.ok || strings.Join(got, ",") != strings.Join(c.want, ",") {
			t.Errorf("%s: targets = %v, %v; want %v, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}
