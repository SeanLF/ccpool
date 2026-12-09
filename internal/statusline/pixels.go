package statusline

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/SeanLF/ccpool/internal/paths"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/termimg"
)

const Days = days

const (
	pixID  = 173
	pixW   = days * 40
	pixH   = 84
	pixCol = 40

	pixRefresh = 60
)

var ttyLookup = termimg.TTYPath

var (
	pixNeutral = color.NRGBA{178, 178, 178, 255}
	pixDim     = color.NRGBA{100, 100, 100, 255}
	pixLight   = color.NRGBA{245, 245, 245, 255}
	pixDark    = color.NRGBA{30, 30, 30, 255}
	pixTrack   = color.NRGBA{205, 205, 205, 58}
)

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
		key := hex.EncodeToString(sum[:8])
		marker := paths.PixelMarker(path)
		if sentRecently(marker, key, now) {
			return termimg.Placeholders(pixID, days)
		}
		if termimg.Send(path, termimg.Upload(pixID, days, img)) != nil {
			_ = os.Remove(marker)
			return dayBar(usedFrac, paceFrac, d, pal)
		}
		_ = os.Remove(filepath.Join(paths.Home(), "pixbar.sent"))
		_ = os.WriteFile(marker, []byte(key+"\n"+strconv.FormatInt(now, 10)), 0o600)
		return termimg.Placeholders(pixID, days)
	}
}

func sentRecently(marker, key string, now int64) bool {
	raw, err := os.ReadFile(marker)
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
	if pk >= 0 {
		rect(pk*pixCol+4, 0, (pk+1)*pixCol-4, pixH, pixTrack)
	}
	for k := range days {
		x0, x1 := k*pixCol+4, (k+1)*pixCol-4
		f := min(max(usedFrac*days-float64(k), 0), 1)
		if f <= 0 {
			if k <= pk {
				rect(x0, pixH-4, x1, pixH, pixDim)
			} else {
				mid := (x0 + x1) / 2
				rect(mid-5, pixH-11, mid+5, pixH-1, pixDim)
			}
			continue
		}
		top := pixH - max(rb.RoundToInt(f*pixH), 2)
		if f < 1 && k != pk {
			rect(x0, 0, x1, top, pixTrack)
		}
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
		rect(x0, paceY-7, x1, paceY-3, pixDark)
		rect(x0, paceY-3, x1, paceY+3, pixLight)
		rect(x0, paceY+3, x1, paceY+7, pixDark)
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func SampleBar() ([]byte, error) { return drawBar(0.64, 0.536, 10) }
