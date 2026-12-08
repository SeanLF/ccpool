// Package testenv sandboxes a test binary away from the developer's real ~/.claude and ~/.ccpool.
// Every package with tests calls Main from its TestMain; paths.UserHome panics in a test that skipped it.
package testenv

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/SeanLF/ccpool/internal/paths"
)

// keep survives the scrub: it asks the conformance suites to rewrite goldens, not where to read or write.
var keep = map[string]bool{"CCPOOL_UPDATE_GOLDEN": true}

// Main points HOME at a fresh temp dir, clears every CCPOOL_*/USAGE_* the developer's shell exported
// (an exported CCPOOL_DB would otherwise aim a test at the real DB), and stubs ccusage to fail so no
// test spawns `npx ccusage` against the network. Tests that need any of these set them with t.Setenv.
func Main(m *testing.M) {
	home := Setup()
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

// Setup does Main's sandboxing for a TestMain that hands m to something else that exits (testscript),
// and returns the temp HOME.
func Setup() string {
	// Already sandboxed: testscript re-executes this binary for each `ccpool` in a script, and that
	// child must keep the CCPOOL_* paths the script set rather than be scrubbed again.
	if home := os.Getenv(paths.SandboxEnv); home != "" {
		return home
	}
	home, err := os.MkdirTemp("", "ccpool-test-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testenv:", err)
		os.Exit(2)
	}
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if (strings.HasPrefix(k, "CCPOOL_") || strings.HasPrefix(k, "USAGE_")) && !keep[k] {
			os.Unsetenv(k)
		}
	}
	os.Setenv("HOME", home)
	os.Setenv("CCPOOL_CCUSAGE_CMD", "false")
	os.Setenv(paths.SandboxEnv, home)
	return home
}
