package termimg

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
)

const (
	probeTicks = 20
	lateTicks  = 5
)

var (
	da1Reply  = regexp.MustCompile(`\x1b\[\?[0-9;]*c`)
	escapeSeq = regexp.MustCompile(`\x1b(_[^\x1b]*\x1b\\|\[[0-9;?]*[ -/]*[@-~]|.)`)
)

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
	drain(fd, buf)
	return kittyReplyOK(reply), nil
}

func drain(fd int, buf []byte) {
	for range probeTicks {
		if n, err := ttyRead(fd, buf); err != nil || n == 0 {
			return
		}
	}
}

func drainLate(fd int) {
	restore, err := probeMode(fd)
	if err != nil {
		return
	}
	defer restore()
	buf := make([]byte, 256)
	for range lateTicks {
		if n, err := ttyRead(fd, buf); err != nil {
			return
		} else if n > 0 {
			drain(fd, buf)
			return
		}
	}
}

func readAnswer(fd int) string {
	var line []byte
	b := make([]byte, 1)
	for {
		n, err := ttyRead(fd, b)
		if err != nil || n == 0 || b[0] == '\n' {
			break
		}
		if len(line) < 256 {
			line = append(line, b[0])
		}
	}
	return cleanAnswer(string(line))
}

func cleanAnswer(line string) string {
	return strings.ToLower(strings.TrimSpace(escapeSeq.ReplaceAllString(line, "")))
}

func Probe(out io.Writer, id, cols int, img []byte) (bool, error) {
	fd, err := openProbeTTY()
	if err != nil {
		return false, err
	}
	defer ttyClose(fd)
	reset := saveMode(fd)
	var uploaded atomic.Bool
	forget := func() {
		if uploaded.Load() {
			_ = ttyWrite(fd, fmt.Appendf(nil, "\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", id))
		}
	}
	defer forget()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sig)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-sig:
			forget()
			reset()
			fmt.Fprintln(out)
			os.Exit(130)
		case <-done:
		}
	}()
	ok, err := queryKitty(fd)
	if err != nil || !ok {
		return false, err
	}
	if err := ttyWrite(fd, Upload(id, cols, img)); err != nil {
		return false, err
	}
	uploaded.Store(true)
	drainLate(fd)
	fmt.Fprintf(out, "\n    %s\n\n", Placeholders(id, cols))
	fmt.Fprint(out, "Do you see a small bar chart just above (grey columns, one topped with red)? [y/N] ")
	ans := readAnswer(fd)
	return ans == "y" || ans == "yes", nil
}
