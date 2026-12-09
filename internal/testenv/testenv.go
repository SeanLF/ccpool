package testenv

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeanLF/ccpool/internal/paths"
)

var keep = map[string]bool{"CCPOOL_UPDATE_GOLDEN": true}

type runner interface{ Run() int }

type sandboxed struct{ m runner }

func Wrap(m runner) runner { return sandboxed{m} }

func (s sandboxed) Run() int {
	_, inherited := os.LookupEnv(paths.SandboxEnv)
	home := Setup()
	code := s.m.Run()
	if !inherited {
		if err := os.RemoveAll(home); err != nil {
			fmt.Fprintln(os.Stderr, "testenv: sandbox left behind:", err)
		}
	}
	return code
}

func Main(m *testing.M) { os.Exit(Wrap(m).Run()) }

func Setup() string {
	if home := os.Getenv(paths.SandboxEnv); home != "" {
		return home
	}
	pinGoCaches()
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
	os.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	os.Setenv("CCPOOL_CCUSAGE_CMD", "false")
	os.Setenv(paths.SandboxEnv, home)
	silenceGoTelemetry()
	return home
}

func pinGoCaches() {
	if os.Getenv("GOMODCACHE") == "" {
		if gopath := os.Getenv("GOPATH"); gopath != "" {
			os.Setenv("GOMODCACHE", filepath.Join(strings.Split(gopath, string(os.PathListSeparator))[0], "pkg", "mod"))
		} else if real, err := os.UserHomeDir(); err == nil {
			os.Setenv("GOMODCACHE", filepath.Join(real, "go", "pkg", "mod"))
		}
	}
	if os.Getenv("GOCACHE") == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			os.Setenv("GOCACHE", filepath.Join(dir, "go-build"))
		}
	}
}

func silenceGoTelemetry() {
	dir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	dir = filepath.Join(dir, "go", "telemetry")
	if os.MkdirAll(dir, 0o755) == nil {
		os.WriteFile(filepath.Join(dir, "mode"), []byte("off"), 0o644)
	}
}
