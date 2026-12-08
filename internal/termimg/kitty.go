package termimg

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"syscall"
)

var marks = [7]string{"̅", "̍", "̎", "̐", "̒", "̽", "̾"}

func Upload(id, cols int, png []byte) []byte {
	enc := base64.StdEncoding.EncodeToString(png)
	var b bytes.Buffer
	for i := 0; i < len(enc); i += 4096 {
		end := min(i+4096, len(enc))
		more := 0
		if end < len(enc) {
			more = 1
		}
		ctl := fmt.Sprintf("q=2,m=%d", more)
		if i == 0 {
			ctl = fmt.Sprintf("a=T,U=1,i=%d,f=100,c=%d,r=1,q=2,m=%d", id, cols, more)
		}
		b.WriteString("\x1b_G" + ctl + ";" + enc[i:end] + "\x1b\\")
	}
	return b.Bytes()
}

var errShortWrite = errors.New("short write to tty")

func Send(path string, msg []byte) error {
	fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	n, err := syscall.Write(fd, msg)
	if err == nil && n == len(msg) {
		return nil
	}
	if n > 0 {
		_, _ = syscall.Write(fd, []byte("\x1b\\\x1b_Gq=2,m=0;\x1b\\"))
	}
	if err != nil {
		return err
	}
	return errShortWrite
}

func Placeholders(id, cols int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\x1b[38;5;%dm", id)
	for c := range min(cols, len(marks)) {
		b.WriteString("\U0010EEEE" + marks[0] + marks[c])
	}
	b.WriteString("\x1b[39m")
	return b.String()
}
