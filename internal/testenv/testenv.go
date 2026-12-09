package testenv

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/SeanLF/ccpool/internal/paths"
)

var keep = map[string]bool{"CCPOOL_UPDATE_GOLDEN": true}

func Main(m *testing.M) {
	_, inherited := os.LookupEnv(paths.SandboxEnv)
	home := Setup()
	code := m.Run()
	if !inherited {
		os.RemoveAll(home)
	}
	os.Exit(code)
}

func Setup() string {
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
	for _, k := range []string{"TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TMUX", "STY", "ZELLIJ", "HERDR_SESSION", "NVIM", "VIM_TERMINAL", "INSIDE_EMACS", "DVTM", "VTE_VERSION", "KONSOLE_VERSION", "HC_TERMINAL_ID"} {
		os.Unsetenv(k)
	}
	os.Setenv("TERM", "xterm-256color")
	os.Setenv("HOME", home)
	os.Setenv("CCPOOL_CCUSAGE_CMD", "false")
	os.Setenv(paths.SandboxEnv, home)
	return home
}
