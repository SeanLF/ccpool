package statusline

import (
	"bytes"
	"image/png"
	"strings"
	"testing"
)

func TestPixelsOK(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"rex", map[string]string{"TERM_PROGRAM": "rex"}, true},
		{"unknown terminal", map[string]string{"TERM_PROGRAM": "iTerm.app"}, false},
		{"no terminal named", map[string]string{"TERM_PROGRAM": ""}, false},
		{"herdr pane", map[string]string{"TERM_PROGRAM": "herdr"}, false},
		{"rex inside tmux", map[string]string{"TERM_PROGRAM": "rex", "TMUX": "/tmp/tmux-1/default,1,0"}, false},
		{"rex inside herdr", map[string]string{"TERM_PROGRAM": "rex", "HERDR_SESSION": "s"}, false},
		{"rex inside zellij", map[string]string{"TERM_PROGRAM": "rex", "ZELLIJ": "0"}, false},
		{"rex inside screen", map[string]string{"TERM_PROGRAM": "rex", "STY": "1.pts"}, false},
		{"switched off", map[string]string{"TERM_PROGRAM": "rex", "CCPOOL_PIXELS": "0"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, k := range []string{"TERM_PROGRAM", "TMUX", "STY", "ZELLIJ", "HERDR_SESSION", "CCPOOL_PIXELS"} {
				t.Setenv(k, c.env[k])
			}
			if got := pixelsOK(); got != c.want {
				t.Errorf("pixelsOK() = %v, want %v", got, c.want)
			}
		})
	}
}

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
	neutral := [3]uint32{178, 178, 178}
	red := [3]uint32{255, 70, 70}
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
	img, _ := png.Decode(bytes.NewReader(raw))
	for y := range pixH {
		for x := range pixW {
			r, g, _, a := img.At(x, y).RGBA()
			if a != 0 && r>>8 > g>>8+40 {
				t.Fatalf("red pixel at %d,%d under pace", x, y)
			}
		}
	}
}

func TestKittyUploadChunks(t *testing.T) {
	msg := string(kittyUpload(bytes.Repeat([]byte{7}, 5000)))
	if !strings.HasPrefix(msg, "\x1b_Ga=T,U=1,i=173,f=100,c=7,r=1,q=2,m=1;") {
		t.Errorf("first chunk header: %q", msg[:60])
	}
	if n := strings.Count(msg, "\x1b_G"); n != 2 {
		t.Errorf("chunks = %d, want 2", n)
	}
	if !strings.Contains(msg, "\x1b_Gm=0;") || !strings.HasSuffix(msg, "\x1b\\") {
		t.Errorf("last chunk not closed: %q", msg[len(msg)-20:])
	}
}

func TestPlaceholdersSpanSevenCells(t *testing.T) {
	p := placeholders()
	if n := strings.Count(p, "\U0010EEEE"); n != days {
		t.Errorf("cells = %d, want %d", n, days)
	}
	if !strings.HasPrefix(p, "\x1b[38;5;173m") || !strings.HasSuffix(p, "\x1b[39m") {
		t.Errorf("placeholders not coloured with the image id: %q", p)
	}
}

func TestPixelBarFallsBackToTextWithoutColour(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	pal := loadPalette()
	if got, want := pixelBar(0.5, 0.5, 0, pal), dayBar(0.5, 0.5, 0, pal); got != want {
		t.Errorf("pixelBar without colour = %q, want the text bar %q", got, want)
	}
}

func TestUploadFailsOnMissingTTY(t *testing.T) {
	if err := upload("/nonexistent/tty", []byte("x")); err == nil {
		t.Error("upload to a missing tty succeeded")
	}
}
