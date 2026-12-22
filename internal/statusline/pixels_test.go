package statusline

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeanLF/ccpool/internal/termimg"
)

func TestDrawBarSplitsTodayAtPace(t *testing.T) {
	raw, err := drawBar(0.64, 0.536, 10)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != pixW || b.Dy() != pixH {
		t.Fatalf("size %v, want %dx%d", b, pixW, pixH)
	}
	at := func(x, y int) [3]uint32 {
		r, g, b, _ := img.At(x, y).RGBA()
		return [3]uint32{r >> 8, g >> 8, b >> 8}
	}
	neutral := [3]uint32{uint32(pixNeutral.R), uint32(pixNeutral.G), uint32(pixNeutral.B)}
	c := tintRGB(10)
	red := [3]uint32{uint32(c[0]), uint32(c[1]), uint32(c[2])}
	today := 3*pixCol + pixCol/2
	if got := at(today, pixH-5); got != neutral {
		t.Errorf("today below pace = %v, want neutral", got)
	}
	if got := at(today, 5); got != red {
		t.Errorf("today above pace = %v, want red", got)
	}
	if got := at(pixCol/2, pixH/2); got != neutral {
		t.Errorf("past day = %v, want neutral", got)
	}
	if got := at(4*pixCol+pixCol/2, pixH-5); got != red {
		t.Errorf("tomorrow's overflow = %v, want red", got)
	}
}

func TestDrawBarUnderPaceHasNoRed(t *testing.T) {
	raw, err := drawBar(0.40, 0.50, -10)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	for y := range pixH {
		for x := range pixW {
			r, g, _, a := img.At(x, y).RGBA()
			if a != 0 && r>>8 > g>>8+40 {
				t.Fatalf("red pixel at %d,%d under pace", x, y)
			}
		}
	}
}

func TestPixelBarFallsBackToTextWithoutColour(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	pal := loadPalette()
	if got, want := pixelBarAt(1_800_000_000)(0.5, 0.5, 0, pal), dayBar(0.5, 0.5, 0, pal); got != want {
		t.Errorf("pixelBar without colour = %q, want the text bar %q", got, want)
	}
}

func TestPixelBarUploadsOnlyWhenChangedOrStale(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "")
	t.Setenv("CCPOOL_COLOR", "")
	t.Setenv("CCPOOL_BAR_COLOR", "")
	t.Setenv("CCPOOL_HOME", t.TempDir())
	tty := filepath.Join(t.TempDir(), "tty")
	if err := os.WriteFile(tty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	prev := ttyLookup
	ttyLookup = func() string { return tty }
	t.Cleanup(func() { ttyLookup = prev })
	pal := loadPalette()
	uploaded := func() bool {
		raw, _ := os.ReadFile(tty)
		_ = os.WriteFile(tty, nil, 0o600)
		return strings.Contains(string(raw), "a=T,")
	}
	const now = int64(1_800_000_000)
	steps := []struct {
		name string
		at   int64
		used float64
		want bool
	}{
		{"first render uploads", now, 0.5, true},
		{"same image soon after: no upload", now + 1, 0.5, false},
		{"changed image uploads", now + 2, 0.6, true},
		{"same image a minute later re-uploads", now + 2 + pixRefresh, 0.6, true},
	}
	for _, s := range steps {
		if got := pixelBarAt(s.at)(s.used, 0.5, 0, pal); got != termimg.Placeholders(pixID, days) {
			t.Fatalf("%s: got %q, want placeholders", s.name, got)
		}
		if got := uploaded(); got != s.want {
			t.Errorf("%s: uploaded = %v, want %v", s.name, got, s.want)
		}
	}
}

func TestPixelBarFallsBackWhenUploadFails(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "")
	t.Setenv("CCPOOL_COLOR", "")
	t.Setenv("CCPOOL_BAR_COLOR", "")
	t.Setenv("CCPOOL_HOME", t.TempDir())
	prev := ttyLookup
	ttyLookup = func() string { return "/nonexistent/tty" }
	t.Cleanup(func() { ttyLookup = prev })
	pal := loadPalette()
	if got, want := pixelBarAt(1_800_000_000)(0.5, 0.5, 0, pal), dayBar(0.5, 0.5, 0, pal); got != want {
		t.Errorf("got %q, want the text bar %q", got, want)
	}
}

func TestPixelMarkersArePerTerminal(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "")
	t.Setenv("CCPOOL_COLOR", "")
	t.Setenv("CCPOOL_BAR_COLOR", "")
	t.Setenv("CCPOOL_HOME", t.TempDir())
	dir := t.TempDir()
	a, b := filepath.Join(dir, "ttys001"), filepath.Join(dir, "ttys002")
	for _, p := range []string{a, b} {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pal := loadPalette()
	prev := ttyLookup
	t.Cleanup(func() { ttyLookup = prev })
	render := func(tty string, at int64) bool {
		ttyLookup = func() string { return tty }
		_ = os.WriteFile(tty, nil, 0o600)
		pixelBarAt(at)(0.5, 0.5, 0, pal)
		raw, _ := os.ReadFile(tty)
		return len(raw) > 0
	}
	const now = int64(1_800_000_000)
	if !render(a, now) || !render(b, now) {
		t.Fatal("first render in each pane should upload")
	}
	if render(a, now+1) || render(b, now+1) {
		t.Error("a second pane made the first re-upload an unchanged image")
	}
}

func TestDrawBarFadesUnusedDaysUpToTodayAndDotsTheRest(t *testing.T) {
	const full, faded, dot = "full", "faded", "dot"
	cases := []struct {
		name       string
		used, pace float64
		d          int
		want       [days]string
	}{
		{"far under pace", 0.20, 0.746, -54, [days]string{full, faded, faded, faded, faded, faded, dot}},
		{"fresh week", 0, 0.05, -5, [days]string{faded, dot, dot, dot, dot, dot, dot}},
		{"past pace into tomorrow", 0.64, 0.536, 10, [days]string{full, full, full, full, faded, dot, dot}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw, err := drawBar(c.used, c.pace, c.d)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			alpha := func(x, y int) uint32 {
				_, _, _, a := img.At(x, y).RGBA()
				return a >> 8
			}
			for k, want := range c.want {
				mid := k*pixCol + pixCol/2
				got := "empty"
				switch top := alpha(mid, 2); {
				case top == 255:
					got = full
				case top == uint32(pixTrack.A):
					got = faded
				case top == 0 && alpha(mid, pixH-5) == 255 && alpha(mid-12, pixH-3) == 0:
					got = dot
				}
				if got != want {
					t.Errorf("day %d is %s, want %s", k, got, want)
				}
			}
		})
	}
}

func TestDrawBarMarksPaceWithAPill(t *testing.T) {
	raw, err := drawBar(0.40, 0.33, 7)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	pace := 0.33
	pk := int(pace * days)
	cx := pk*pixCol + pixCol/2
	cy := pixH - int((pace*days-float64(pk))*pixH)
	at := func(x, y int) [3]uint32 {
		r, g, b, _ := img.At(x, y).RGBA()
		return [3]uint32{r >> 8, g >> 8, b >> 8}
	}
	light := [3]uint32{uint32(pixLight.R), uint32(pixLight.G), uint32(pixLight.B)}
	dark := [3]uint32{uint32(pixDark.R), uint32(pixDark.G), uint32(pixDark.B)}
	if got := at(cx, cy); got != light {
		t.Errorf("pill core = %v, want %v", got, light)
	}
	for _, y := range []int{cy - int(pixKnobH)/2 + 1, cy + int(pixKnobH)/2 - 1} {
		if got := at(cx, y); got != dark {
			t.Errorf("pill rim at y=%d = %v, want %v", y, got, dark)
		}
	}
}

func TestDrawBarFitsOneTTYWrite(t *testing.T) {
	for _, c := range []struct {
		used, pace float64
		d          int
	}{{0.15, 0.19, -4}, {0.36, 0.33, 0}, {0.40, 0.33, 7}, {0.64, 0.536, 10}, {1, 0.99, 12}} {
		raw, err := drawBar(c.used, c.pace, c.d)
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) > 700 {
			t.Errorf("%+v: PNG is %d bytes, want 700 or less so the upload fits one non-blocking tty write", c, len(raw))
		}
	}
}
