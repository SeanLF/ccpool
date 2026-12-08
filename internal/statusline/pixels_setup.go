package statusline

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/SeanLF/ccpool/internal/paths"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

type PixelState int

const (
	PixelOff PixelState = iota
	PixelBlocked
	PixelBuiltin
	PixelApproved
	PixelUntested
)

var (
	builtinPixelTerms = []string{"rex", "kitty", "ghostty"}
	editorVars        = []string{"NVIM", "VIM_TERMINAL", "INSIDE_EMACS", "DVTM"}
	muxVars           = map[string]string{"TMUX": "tmux", "STY": "screen", "ZELLIJ": "zellij", "HERDR_SESSION": "herdr"}
	da1Reply          = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)
)

const (
	lateReply = 500 * time.Millisecond
	pollStep  = 50 * time.Millisecond
)

func termKey() string {
	if p := strings.ToLower(strings.TrimSpace(os.Getenv("TERM_PROGRAM"))); p != "" {
		return p
	}
	if t := os.Getenv("TERM"); t == "xterm-kitty" {
		return "kitty"
	}
	return ""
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
	for v, owner := range muxVars {
		if os.Getenv(v) != "" && owner != key {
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
	return strings.Fields(string(raw))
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

func queryKitty(tty *os.File, wait time.Duration) (bool, error) {
	fd := int(tty.Fd())
	old, err := term.MakeRaw(fd)
	if err != nil {
		return false, err
	}
	defer func() { _ = term.Restore(fd, old) }()
	if _, err := tty.WriteString("\x1b_Gi=31,s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\\x1b[c"); err != nil {
		return false, err
	}
	var reply []byte
	buf := make([]byte, 256)
	left := int(wait / pollStep)
	sawDA1 := false
	for ; left > 0 && !kittyReplyOK(reply); left-- {
		if !sawDA1 && da1Reply.Match(reply) {
			sawDA1 = true
			left = min(left, int(lateReply/pollStep))
		}
		n, err := unix.Poll([]unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}, int(pollStep/time.Millisecond))
		if err != nil && err != unix.EINTR {
			return false, err
		}
		if n <= 0 {
			continue
		}
		k, err := tty.Read(buf)
		if err != nil {
			return false, err
		}
		reply = append(reply, buf[:k]...)
	}
	return kittyReplyOK(reply), nil
}

func ProbePixels(out io.Writer) (bool, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false, err
	}
	defer tty.Close()
	ok, err := queryKitty(tty, 2*time.Second)
	if err != nil || !ok {
		return false, err
	}
	img, err := drawBar(0.64, 0.536, 10)
	if err != nil {
		return false, err
	}
	if _, err := tty.Write(kittyUpload(img)); err != nil {
		return false, err
	}
	fmt.Fprintf(out, "\n    %s\n\n", placeholders())
	fmt.Fprint(out, "Do you see a small bar chart just above (grey columns, one topped with red)? [y/N] ")
	line, _ := bufio.NewReader(tty).ReadString('\n')
	ans := strings.ToLower(strings.TrimSpace(line))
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
