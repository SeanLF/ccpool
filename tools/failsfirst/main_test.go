package main

import (
	"bytes"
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
	// a truncated pair is dropped, not read out of bounds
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

func TestRunSkipsBeforeAnythingElse(t *testing.T) {
	var out, errb bytes.Buffer
	// no branch argument and no git repo needed: the skip check comes first
	code := run(nil, func(k string) string {
		if k == "NO_FAILFIRST" {
			return "1"
		}
		return ""
	}, &out, &errb)
	if code != 0 || out.String() != "fails-first: skipped (NO_FAILFIRST=1)\n" || errb.Len() != 0 {
		t.Errorf("code %d, stdout %q, stderr %q", code, out.String(), errb.String())
	}
}

func TestRunUsage(t *testing.T) {
	var out, errb bytes.Buffer
	code := run(nil, func(string) string { return "" }, &out, &errb)
	if code != 2 || !strings.HasPrefix(out.String(), "fails-first: error:") {
		t.Errorf("code %d, stdout %q", code, out.String())
	}
}
