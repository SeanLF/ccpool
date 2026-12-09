package termimg

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"

	"github.com/SeanLF/ccpool/internal/paths"
)

type State int

const (
	Off State = iota
	Blocked
	Builtin
	Approved
	Untested
)

var (
	builtin     = []string{"rex", "ghostty", "herdr-app"}
	editorVars  = []string{"NVIM", "VIM_TERMINAL", "INSIDE_EMACS", "DVTM"}
	muxNames    = []string{"tmux", "herdr", "zellij", "screen"}
	builtinTERM = map[string][]string{
		"rex":     {"xterm-256color"},
		"ghostty": {"xterm-ghostty"},
	}
	muxVars = [][2]string{{"ZELLIJ", "zellij"}, {"STY", "screen"}, {"TMUX", "tmux"}, {"HERDR_SESSION", "herdr"}}
)

func termKey() string {
	prog := strings.ToLower(strings.TrimSpace(os.Getenv("TERM_PROGRAM")))
	if strings.ContainsFunc(prog, unicode.IsControl) {
		prog = ""
	}
	if slices.Contains(muxNames, prog) {
		return prog
	}
	for _, mv := range muxVars {
		if os.Getenv(mv[0]) != "" {
			return mv[1]
		}
	}
	if termEnv() == "xterm-kitty" {
		return "kitty"
	}
	if prog == "ghostty" && os.Getenv("HC_TERMINAL_ID") != "" && termEnv() == "xterm-256color" &&
		os.Getenv("VTE_VERSION") == "" && os.Getenv("KONSOLE_VERSION") == "" {
		return "herdr-app"
	}
	if inherited(prog) {
		return ""
	}
	return prog
}

func inherited(prog string) bool {
	if want, ok := builtinTERM[prog]; ok {
		t := termEnv()
		if !slices.Contains(want, t) {
			return true
		}
		if t != "xterm-256color" {
			return false
		}
	}
	return os.Getenv("VTE_VERSION") != "" || os.Getenv("KONSOLE_VERSION") != ""
}

func Detect() (string, State) {
	key := termKey()
	if os.Getenv("CCPOOL_PIXELS") == "0" || os.Getenv("CCPOOL_BAR_COLOR") != "" {
		return key, Off
	}
	for _, v := range editorVars {
		if os.Getenv(v) != "" {
			return key, Blocked
		}
	}
	switch {
	case key == "":
		return key, Blocked
	case slices.Contains(builtin, key):
		return key, Builtin
	case slices.Contains(approved(), key):
		return key, Approved
	}
	return key, Untested
}

func termEnv() string { return strings.TrimSpace(os.Getenv("TERM")) }

func OK() bool {
	_, st := Detect()
	return st == Builtin || st == Approved
}

func approved() []string {
	raw, err := os.ReadFile(paths.PixelTerminals())
	if err != nil {
		return nil
	}
	term := termEnv()
	var out []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		name, t, tagged := strings.Cut(line, "\t")
		name = strings.TrimSpace(name)
		if name != "" && tagged && term != "" && strings.TrimSpace(t) == term {
			out = append(out, name)
		}
	}
	return out
}

var errBadTERM = errors.New("TERM is empty or has control characters")

func CanApprove() error {
	if t := termEnv(); t == "" || strings.ContainsFunc(t, unicode.IsControl) {
		return errBadTERM
	}
	return nil
}

func Approve(key string) error {
	if key == "" {
		return nil
	}
	if err := CanApprove(); err != nil {
		return err
	}
	if slices.Contains(approved(), key) {
		return nil
	}
	if err := os.MkdirAll(paths.Home(), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(paths.PixelTerminals(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, werr := fmt.Fprintf(f, "%s\t%s\n", key, termEnv())
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}
