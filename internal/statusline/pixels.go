package statusline

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/png"
	"math"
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

	pixColW   = 30.0
	pixRadius = 3.0
	pixKnobW  = 38.0
	pixKnobH  = 18.0
	pixRim    = 3.5
)

var ttyLookup = termimg.TTYPath

var (
	pixNeutral    = color.NRGBA{150, 150, 150, 255}
	pixDim        = color.NRGBA{128, 128, 128, 255}
	pixLight      = color.NRGBA{250, 250, 250, 255}
	pixDark       = color.NRGBA{24, 24, 24, 255}
	pixTrack      = color.NRGBA{128, 128, 128, 41}
	pixTrackToday = color.NRGBA{128, 128, 128, 66}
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
	fill := func(x0, y0, x1, y1, r float64, c color.NRGBA, lo, hi float64) {
		lo, hi = max(y0, lo, 0), min(y1, hi, pixH)
		for y := int(lo); y < int(math.Ceil(hi)); y++ {
			for x := int(max(x0, 0)); x < int(math.Ceil(min(x1, pixW))); x++ {
				n := 0
				for sy := range 4 {
					for sx := range 4 {
						px, py := float64(x)+(float64(sx)+0.5)/4, float64(y)+(float64(sy)+0.5)/4
						qx, qy := min(max(px, x0+r), x1-r), min(max(py, y0+r), y1-r)
						if px >= x0 && px <= x1 && py >= lo && py <= hi && (px-qx)*(px-qx)+(py-qy)*(py-qy) <= r*r {
							n++
						}
					}
				}
				if n > 0 {
					img.SetNRGBA(x, y, over(img.NRGBAAt(x, y), c, math.Round(float64(n)/2)/8))
				}
			}
		}
	}
	shape := func(x0, y0, x1, y1, r float64, c color.NRGBA) { fill(x0, y0, x1, y1, r, c, 0, pixH) }
	ahead := pixNeutral
	if d >= 1 {
		c := tintRGB(d)
		ahead = color.NRGBA{c[0], c[1], c[2], 255}
	}
	pk := -1
	paceY := float64(pixH)
	if paceFrac >= 0 {
		pk = min(int(paceFrac*days), days-1)
		paceY = pixH - float64(rb.RoundToInt((paceFrac*days-float64(pk))*pixH))
	}
	for k := range days {
		mid := float64(k*pixCol) + pixCol/2
		x0, x1 := mid-pixColW/2, mid+pixColW/2
		f := min(max(usedFrac*days-float64(k), 0), 1)
		switch {
		case k == pk:
			shape(x0, 0, x1, pixH, pixRadius, pixTrackToday)
		case f > 0 && f < 1:
			shape(x0, 0, x1, pixH, pixRadius, pixTrack)
		}
		if f <= 0 {
			if k <= pk {
				shape(x0, pixH-5, x1, pixH, 2.5, pixDim)
			} else {
				shape(mid-4.5, pixH-10, mid+4.5, pixH-1, 4.5, pixDim)
			}
			continue
		}
		top := float64(pixH - max(rb.RoundToInt(f*pixH), 3))
		switch {
		case k < pk:
			shape(x0, top, x1, pixH, pixRadius, pixNeutral)
		case k == pk:
			fill(x0, top, x1, pixH, pixRadius, pixNeutral, paceY, pixH)
			fill(x0, top, x1, pixH, pixRadius, ahead, 0, paceY)
		default:
			shape(x0, top, x1, pixH, pixRadius, ahead)
		}
	}
	if pk >= 0 {
		cx := float64(pk*pixCol) + pixCol/2
		cy := min(max(paceY, pixKnobH/2), pixH-pixKnobH/2)
		shape(cx-pixKnobW/2, cy-pixKnobH/2, cx+pixKnobW/2, cy+pixKnobH/2, pixKnobH/2, pixDark)
		w, h := pixKnobW-2*pixRim, pixKnobH-2*pixRim
		shape(cx-w/2, cy-h/2, cx+w/2, cy+h/2, h/2, pixLight)
	}
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, paletted(img)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func over(dst, src color.NRGBA, cov float64) color.NRGBA {
	sa := float64(src.A) / 255 * cov
	da := float64(dst.A) / 255
	a := sa + da*(1-sa)
	if a == 0 {
		return color.NRGBA{}
	}
	mix := func(s, d uint8) uint8 { return uint8(math.Round((float64(s)*sa + float64(d)*da*(1-sa)) / a)) }
	return color.NRGBA{mix(src.R, dst.R), mix(src.G, dst.G), mix(src.B, dst.B), uint8(math.Round(a * 255))}
}

func paletted(img *image.NRGBA) image.Image {
	idx := map[color.NRGBA]uint8{}
	var pal color.Palette
	b := img.Bounds()
	out := image.NewPaletted(b, nil)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			if c.A == 0 {
				c = color.NRGBA{}
			}
			i, ok := idx[c]
			if !ok {
				if len(pal) == 256 {
					return img
				}
				i = uint8(len(pal))
				idx[c] = i
				pal = append(pal, c)
			}
			out.Pix[out.PixOffset(x, y)] = i
		}
	}
	out.Palette = pal
	return out
}

func SampleBar() ([]byte, error) { return drawBar(0.64, 0.536, 10) }
