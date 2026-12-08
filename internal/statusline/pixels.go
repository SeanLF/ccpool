package statusline

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/SeanLF/ccpool/internal/paths"
	"github.com/SeanLF/ccpool/internal/rb"
)

const (
	pixID  = 173
	pixW   = days * 40
	pixH   = 84
	pixCol = 40

	pixRefresh = 60
)

var ttyLookup = ttyPath

var placeholderMarks = [days]string{"̅", "̍", "̎", "̐", "̒", "̽", "̾"}

var (
	pixNeutral = color.NRGBA{178, 178, 178, 255}
	pixDim     = color.NRGBA{100, 100, 100, 255}
	pixLight   = color.NRGBA{245, 245, 245, 255}
	pixDark    = color.NRGBA{30, 30, 30, 255}
)

func pixelsOK() bool {
	if os.Getenv("CCPOOL_PIXELS") == "0" || os.Getenv("CCPOOL_BAR_COLOR") != "" {
		return false
	}
	for _, k := range []string{"TMUX", "STY", "ZELLIJ", "HERDR_SESSION", "NVIM", "VIM_TERMINAL", "INSIDE_EMACS", "DVTM"} {
		if os.Getenv(k) != "" {
			return false
		}
	}
	return os.Getenv("TERM_PROGRAM") == "rex"
}

func pixelBarAt(now int64) barFunc {
	return func(usedFrac, paceFrac float64, d int, pal palette) string {
		if pal.tint(d, false) == "" {
			return dayBar(usedFrac, paceFrac, d, pal)
		}
		path := ttyLookup()
		if path == "" {
			return dayBar(usedFrac, paceFrac, d, pal)
		}
		img, err := drawBar(usedFrac, paceFrac, d)
		if err != nil {
			return dayBar(usedFrac, paceFrac, d, pal)
		}
		sum := sha256.Sum256(img)
		key := path + " " + hex.EncodeToString(sum[:8])
		if sentRecently(key, now) {
			return placeholders()
		}
		if upload(path, img) != nil {
			_ = os.Remove(paths.PixelMarker())
			return dayBar(usedFrac, paceFrac, d, pal)
		}
		_ = os.WriteFile(paths.PixelMarker(), []byte(key+"\n"+strconv.FormatInt(now, 10)), 0o600)
		return placeholders()
	}
}

func sentRecently(key string, now int64) bool {
	raw, err := os.ReadFile(paths.PixelMarker())
	if err != nil {
		return false
	}
	k, at, ok := strings.Cut(string(raw), "\n")
	if !ok || k != key {
		return false
	}
	t, err := strconv.ParseInt(at, 10, 64)
	return err == nil && now >= t && now-t < pixRefresh
}

func drawBar(usedFrac, paceFrac float64, d int) ([]byte, error) {
	img := image.NewNRGBA(image.Rect(0, 0, pixW, pixH))
	rect := func(x0, y0, x1, y1 int, c color.NRGBA) {
		for y := max(y0, 0); y < min(y1, pixH); y++ {
			for x := max(x0, 0); x < min(x1, pixW); x++ {
				img.SetNRGBA(x, y, c)
			}
		}
	}
	over := pixNeutral
	if d >= 1 {
		c := tintRGB(d)
		over = color.NRGBA{c[0], c[1], c[2], 255}
	}
	pk := -1
	paceY := pixH
	if paceFrac >= 0 {
		pk = min(int(paceFrac*days), days-1)
		paceY = pixH - rb.RoundToInt((paceFrac*days-float64(pk))*pixH)
	}
	for k := range days {
		x0, x1 := k*pixCol+4, (k+1)*pixCol-4
		f := min(max(usedFrac*days-float64(k), 0), 1)
		if f <= 0 {
			if k <= pk {
				rect(x0, pixH-4, x1, pixH, pixDim)
			} else {
				mid := (x0 + x1) / 2
				rect(mid-2, pixH-5, mid+2, pixH-1, pixDim)
			}
			continue
		}
		top := pixH - max(rb.RoundToInt(f*pixH), 2)
		switch {
		case k < pk:
			rect(x0, top, x1, pixH, pixNeutral)
		case k == pk:
			rect(x0, max(top, paceY), x1, pixH, pixNeutral)
			if top < paceY {
				rect(x0, top, x1, paceY, over)
			}
		default:
			rect(x0, top, x1, pixH, over)
		}
	}
	if pk >= 0 {
		x0, x1 := pk*pixCol+1, (pk+1)*pixCol-1
		rect(x0, paceY-3, x1, paceY-2, pixDark)
		rect(x0, paceY-2, x1, paceY, pixLight)
		rect(x0, paceY, x1, paceY+1, pixDark)
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func kittyUpload(data []byte) []byte {
	enc := base64.StdEncoding.EncodeToString(data)
	var b bytes.Buffer
	for i := 0; i < len(enc); i += 4096 {
		end := min(i+4096, len(enc))
		more := 0
		if end < len(enc) {
			more = 1
		}
		ctl := fmt.Sprintf("q=2,m=%d", more)
		if i == 0 {
			ctl = fmt.Sprintf("a=T,U=1,i=%d,f=100,c=%d,r=1,q=2,m=%d", pixID, days, more)
		}
		b.WriteString("\x1b_G" + ctl + ";" + enc[i:end] + "\x1b\\")
	}
	return b.Bytes()
}

var errShortWrite = errors.New("short write to tty")

func upload(path string, data []byte) error {
	fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_NOCTTY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer syscall.Close(fd)
	msg := kittyUpload(data)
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

func placeholders() string {
	var b strings.Builder
	fmt.Fprintf(&b, "\x1b[38;5;%dm", pixID)
	for c := range days {
		b.WriteString("\U0010EEEE" + placeholderMarks[0] + placeholderMarks[c])
	}
	b.WriteString("\x1b[39m")
	return b.String()
}
