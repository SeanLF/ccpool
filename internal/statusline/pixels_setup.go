package statusline

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/SeanLF/ccpool/internal/paths"
)

type PixelState int

const (
	PixelOff PixelState = iota
	PixelBlocked
	PixelBuiltin
	PixelApproved
	PixelUntested
)

const (
	probeID    = 174
	probeTicks = 20
	lateTicks  = 5
)

var (
	builtinPixelTerms = []string{"rex", "ghostty"}
	editorVars        = []string{"NVIM", "VIM_TERMINAL", "INSIDE_EMACS", "DVTM"}
	muxNames          = []string{"tmux", "herdr", "zellij", "screen"}
	muxVars           = [][2]string{{"ZELLIJ", "zellij"}, {"STY", "screen"}, {"TMUX", "tmux"}, {"HERDR_SESSION", "herdr"}}
	da1Reply          = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)
)

func termKey() string {
	prog := strings.ToLower(strings.TrimSpace(os.Getenv("TERM_PROGRAM")))
	if slices.Contains(muxNames, prog) {
		return prog
	}
	for _, mv := range muxVars {
		if os.Getenv(mv[0]) != "" {
			return mv[1]
		}
	}
	if os.Getenv("TERM") == "xterm-kitty" {
		return "kitty"
	}
	return prog
}

func Pixels() (string, PixelState) {
	key := termKey()
	if os.Getenv("CCPOOL_PIXELS") == "0" || os.Getenv("CCPOOL_BAR_COLOR") != "" {
		return key, PixelOff
	}
	for _, v := range editorVars {
		if os.Getenv(v) != "" {
			return key, PixelBlocked
		}
	}
	switch {
	case key == "":
		return key, PixelBlocked
	case slices.Contains(builtinPixelTerms, key):
		return key, PixelBuiltin
	case slices.Contains(approvedTerms(), key):
		return key, PixelApproved
	}
	return key, PixelUntested
}

func pixelsOK() bool {
	_, st := Pixels()
	return st == PixelBuiltin || st == PixelApproved
}

func approvedTerms() []string {
	raw, err := os.ReadFile(paths.PixelTerminals())
	if err != nil {
		return nil
	}
	var out []string
	for line := range strings.SplitSeq(string(raw), "\n") {
		if t := strings.TrimSpace(line); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func ApprovePixelTerminal(key string) error {
	if key == "" || slices.Contains(approvedTerms(), key) {
		return nil
	}
	if err := os.MkdirAll(paths.Home(), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(paths.PixelTerminals(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	_, werr := fmt.Fprintln(f, key)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	return werr
}

func kittyReplyOK(reply []byte) bool { return bytes.Contains(reply, []byte("\x1b_Gi=31;OK\x1b\\")) }

func probeDone(reply []byte, quiet int) bool {
	return da1Reply.Match(reply) && (kittyReplyOK(reply) || quiet >= lateTicks)
}

func queryKitty(fd int) (bool, error) {
	restore, err := probeMode(fd)
	if err != nil {
		return false, err
	}
	defer restore()
	if err := ttyWrite(fd, []byte("\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\\x1b[c")); err != nil {
		return false, err
	}
	var reply []byte
	buf := make([]byte, 256)
	quiet := 0
	for range probeTicks {
		n, err := ttyRead(fd, buf)
		if err != nil {
			return false, err
		}
		if n > 0 {
			reply = append(reply, buf[:n]...)
			quiet = 0
		} else {
			quiet++
		}
		if probeDone(reply, quiet) {
			break
		}
	}
	for {
		if n, err := ttyRead(fd, buf); err != nil || n == 0 {
			break
		}
	}
	return kittyReplyOK(reply), nil
}

func readAnswer(fd int) string {
	var line []byte
	b := make([]byte, 1)
	for len(line) < 64 {
		n, err := ttyRead(fd, b)
		if err != nil || n == 0 || b[0] == '\n' {
			break
		}
		line = append(line, b[0])
	}
	return strings.ToLower(strings.TrimSpace(string(line)))
}

func ProbePixels(out io.Writer) (bool, error) {
	fd, err := openProbeTTY()
	if err != nil {
		return false, err
	}
	defer ttyClose(fd)
	ok, err := queryKitty(fd)
	if err != nil || !ok {
		return false, err
	}
	img, err := drawBar(0.64, 0.536, 10)
	if err != nil {
		return false, err
	}
	if err := ttyWrite(fd, kittyUploadAs(probeID, img)); err != nil {
		return false, err
	}
	fmt.Fprintf(out, "\n    %s\n\n", placeholdersFor(probeID))
	fmt.Fprint(out, "Do you see a small bar chart just above (grey columns, one topped with red)? [y/N] ")
	ans := readAnswer(fd)
	return ans == "y" || ans == "yes", nil
}

func PixelSetup(apply bool, out io.Writer) {
	key, st := Pixels()
	if key == "" {
		return
	}
	name := key
	switch st {
	case PixelOff:
		fmt.Fprintln(out, "pixel bar: off (CCPOOL_PIXELS=0 or CCPOOL_BAR_COLOR set); using the text bar")
	case PixelBlocked:
		fmt.Fprintf(out, "pixel bar: not available in %s here; using the text bar\n", name)
	case PixelBuiltin:
		fmt.Fprintf(out, "pixel bar: on (%s)\n", key)
	case PixelApproved:
		fmt.Fprintf(out, "pixel bar: on (%s, tested on this machine)\n", key)
	case PixelUntested:
		if !apply {
			fmt.Fprintf(out, "pixel bar: untested in %s; `ccpool init --apply` checks whether it can show it\n", name)
			return
		}
		if !isTTY(os.Stdin) || !isTTY(os.Stdout) {
			fmt.Fprintf(out, "pixel bar: untested in %s; run `ccpool init --apply` in a terminal to check\n", name)
			return
		}
		fmt.Fprintf(out, "pixel bar: checking whether %s can draw the week as an image...\n", name)
		ok, err := ProbePixels(out)
		switch {
		case err != nil:
			fmt.Fprintf(out, "pixel bar: couldn't check (%v); using the text bar\n", err)
		case !ok:
			fmt.Fprintf(out, "pixel bar: not supported in %s; using the text bar\n", name)
		default:
			if err := ApprovePixelTerminal(key); err != nil {
				fmt.Fprintf(out, "pixel bar: works, but couldn't save that (%v)\n", err)
				return
			}
			fmt.Fprintf(out, "pixel bar: on for %s from now on\n", key)
		}
	}
}
