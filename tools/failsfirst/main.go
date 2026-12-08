// Command failsfirst is the fails-first probe: `go run ./tools/failsfirst BRANCH`. The tests a branch adds or
// changes since main are run against main's code; they must include a failure, or they don't prove the change.
// Exit 0 when they do (or there are none, or NO_FAILFIRST=1 skips the probe for a pure refactor), 1 when they
// pass on main, 2 when the probe could not run or the tests crashed with no failed assertion or build error.
// The last line on stdout is `fails-first: <verdict>`; everything else goes to stderr.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
)

// Verdict is the probe's last line, minus the "fails-first: " prefix.
type Verdict string

const (
	Proved       Verdict = "proved"
	ProvedBuild  Verdict = "proved (build)"
	PassedOnMain Verdict = "passed on main"
	NoNewTests   Verdict = "no new tests"
	Skipped      Verdict = "skipped (NO_FAILFIRST=1)"
)

// ExitCode is 1 only when the tests pass on main; errors are exit 2 and never reach here.
func (v Verdict) ExitCode() int {
	if v == PassedOnMain {
		return 1
	}
	return 0
}

// Change is one line of `git diff --name-status`.
type Change struct{ Status, Path string }

// parseNameStatus reads `git diff --name-status -z --no-renames` output. NUL-separated, so a non-ASCII path
// is not C-quoted.
func parseNameStatus(out string) []Change {
	t := strings.Split(out, "\x00")
	var cs []Change
	for i := 0; i+1 < len(t); i += 2 {
		if t[i+1] != "" { // a truncated pair leaves an empty path
			cs = append(cs, Change{t[i], t[i+1]})
		}
	}
	return cs
}

// kept drops deletions and type changes: only added or modified files can be overlaid onto main.
func kept(cs []Change) []Change {
	var out []Change
	for _, c := range cs {
		if c.Status == "A" || c.Status == "M" {
			out = append(out, c)
		}
	}
	return out
}

func testFilesOf(cs []Change) []string {
	var out []string
	for _, c := range cs {
		if strings.HasSuffix(c.Path, "_test.go") {
			out = append(out, c.Path)
		}
	}
	return out
}

// isFixture: the data a test reads, which the branch may have changed alongside it. Without it a test that
// passes on main's old golden would look like it proves nothing, or one that needs a new fixture would crash.
func isFixture(p string) bool {
	return strings.HasPrefix(p, "testdata/") || strings.Contains(p, "/testdata/") || strings.HasPrefix(p, "conformance/")
}

// overlayOf is every file to copy from the branch onto main: the tests plus their fixtures and goldens.
func overlayOf(cs []Change) []string {
	var out []string
	for _, c := range cs {
		if strings.HasSuffix(c.Path, "_test.go") || isFixture(c.Path) {
			out = append(out, c.Path)
		}
	}
	return out
}

// packageDirs is the unique, sorted `go test` arguments for the test files' directories ("." for the root).
func packageDirs(tests []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range tests {
		d := path.Dir(f)
		if d != "." {
			d = "./" + d
		}
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	sort.Strings(out)
	return out
}

// classify judges a `go test` run on main. ok is false when the failure proves nothing (a crash with no failed
// assertion, a timeout, a missing toolchain): the caller reports that as an error.
func classify(exitCode int, output string) (v Verdict, ok bool) {
	if exitCode == 0 {
		return PassedOnMain, true
	}
	hasLine := func(prefix string) bool {
		for _, l := range strings.Split(output, "\n") {
			if strings.HasPrefix(l, prefix) {
				return true
			}
		}
		return false
	}
	switch {
	case hasLine("--- FAIL:"):
		return Proved, true
	// A test that can't compile against main uses something the change adds.
	case strings.Contains(output, "[build failed]") || strings.Contains(output, "[setup failed]"):
		return ProvedBuild, true
	}
	return "", false
}

func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// probe runs branch's new tests in a throwaway worktree of main and returns the verdict.
func probe(ctx context.Context, branch, cwd string, stderr io.Writer) (Verdict, error) {
	top, err := git(cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	root := strings.TrimSpace(string(top))
	diff, err := git(root, "diff", "--name-status", "-z", "--no-renames", "main..."+branch)
	if err != nil {
		return "", err
	}
	changes := kept(parseNameStatus(string(diff)))
	tests := testFilesOf(changes)
	if len(tests) == 0 {
		return NoNewTests, nil
	}

	tmp, err := os.MkdirTemp("", "failsfirst-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	wt := filepath.Join(tmp, "main")
	if _, err := git(root, "worktree", "add", "--detach", wt, "main"); err != nil {
		return "", err
	}
	// Registered before the overlay so a half-written one is still removed; --force because it is dirty.
	defer func() {
		if _, err := git(root, "worktree", "remove", "--force", wt); err != nil {
			fmt.Fprintln(stderr, "fails-first: warning:", err)
		}
	}()

	for _, f := range overlayOf(changes) {
		b, err := git(root, "show", branch+":"+f)
		if err != nil {
			return "", err
		}
		dst := filepath.Join(wt, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			return "", err
		}
	}

	cmd := exec.CommandContext(ctx, "go", append([]string{"test", "-count=1"}, packageDirs(tests)...)...)
	cmd.Dir = wt
	var out bytes.Buffer
	w := io.MultiWriter(stderr, &out)
	cmd.Stdout, cmd.Stderr = w, w
	code := 0
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return "", err
		}
		code = ee.ExitCode() // -1 when a signal killed it, which classify treats as no proof
	}
	v, ok := classify(code, out.String())
	if !ok {
		return "", fmt.Errorf("go test exited %d with no failed test or build error; that proves nothing", code)
	}
	return v, nil
}

func run(args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	if getenv("NO_FAILFIRST") == "1" {
		fmt.Fprintln(stdout, "fails-first: "+Skipped)
		return 0
	}
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: go run ./tools/failsfirst BRANCH   (NO_FAILFIRST=1 skips a pure refactor)")
		fmt.Fprintln(stdout, "fails-first: error: usage")
		return 2
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(stdout, "fails-first: error:", err)
		return 2
	}
	// A Ctrl-C or kill stops go test and returns here, so the worktree's defer still runs.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	v, err := probe(ctx, args[0], cwd, stderr)
	if err != nil {
		fmt.Fprintln(stdout, "fails-first: error:", err)
		return 2
	}
	if v == PassedOnMain {
		fmt.Fprintf(stderr, "%s: its tests pass on main, so they don't prove the change (NO_FAILFIRST=1 for a pure refactor)\n", args[0])
	}
	fmt.Fprintln(stdout, "fails-first: "+v)
	return v.ExitCode()
}

func main() { os.Exit(run(os.Args[1:], os.Getenv, os.Stdout, os.Stderr)) }
