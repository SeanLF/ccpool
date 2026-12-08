package initcmd

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/SeanLF/ccpool/internal/paths"
)

func clearPixelEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"TERM_PROGRAM", "TERM", "TMUX", "STY", "ZELLIJ", "HERDR_SESSION", "NVIM", "VIM_TERMINAL", "INSIDE_EMACS", "DVTM", "CCPOOL_PIXELS", "CCPOOL_BAR_COLOR"} {
		t.Setenv(k, "")
	}
	t.Setenv("CCPOOL_HOME", t.TempDir())
}

func TestPixelSetupDryRunNeverProbes(t *testing.T) {
	clearPixelEnv(t)
	t.Setenv("TERM_PROGRAM", "wezterm")
	var b bytes.Buffer
	PixelSetup(false, &b)
	if !strings.Contains(b.String(), "untested in wezterm") || strings.Contains(b.String(), "checking") {
		t.Errorf("dry run output: %q", b.String())
	}
	if _, err := os.Stat(paths.PixelTerminals()); err == nil {
		t.Error("dry run wrote the approvals file")
	}
}
