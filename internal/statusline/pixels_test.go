package statusline

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SeanLF/ccpool/internal/paths"
)

func TestPixelsOK(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"rex", map[string]string{"TERM_PROGRAM": "rex"}, true},
		{"unknown terminal", map[string]string{"TERM_PROGRAM": "iTerm.app"}, false},
		{"ghostty", map[string]string{"TERM_PROGRAM": "ghostty"}, true},
		{"wezterm needs a probe", map[string]string{"TERM_PROGRAM": "WezTerm"}, false},
		{"no terminal named", map[string]string{"TERM_PROGRAM": ""}, false},
		{"herdr pane", map[string]string{"TERM_PROGRAM": "herdr"}, false},
		{"rex inside tmux", map[string]string{"TERM_PROGRAM": "rex", "TMUX": "/tmp/tmux-1/default,1,0"}, false},
		{"rex inside herdr", map[string]string{"TERM_PROGRAM": "rex", "HERDR_SESSION": "s"}, false},
		{"rex inside zellij", map[string]string{"TERM_PROGRAM": "rex", "ZELLIJ": "0"}, false},
		{"rex inside screen", map[string]string{"TERM_PROGRAM": "rex", "STY": "1.pts"}, false},
		{"switched off", map[string]string{"TERM_PROGRAM": "rex", "CCPOOL_PIXELS": "0"}, false},
		{"rex inside neovim", map[string]string{"TERM_PROGRAM": "rex", "NVIM": "/tmp/nvim.sock"}, false},
		{"rex inside vim", map[string]string{"TERM_PROGRAM": "rex", "VIM_TERMINAL": "900"}, false},
		{"rex inside emacs", map[string]string{"TERM_PROGRAM": "rex", "INSIDE_EMACS": "29.1,vterm"}, false},
		{"rex inside dvtm", map[string]string{"TERM_PROGRAM": "rex", "DVTM": "0.15"}, false},
		{"custom bar colour keeps text", map[string]string{"TERM_PROGRAM": "rex", "CCPOOL_BAR_COLOR": "\x1b[32m"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, k := range []string{"TERM_PROGRAM", "TMUX", "STY", "ZELLIJ", "HERDR_SESSION", "NVIM", "VIM_TERMINAL", "INSIDE_EMACS", "DVTM", "CCPOOL_PIXELS", "CCPOOL_BAR_COLOR"} {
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

func TestKittyUploadChunks(t *testing.T) {
	msg := string(kittyUpload(bytes.Repeat([]byte{7}, 5000)))
	if !strings.HasPrefix(msg, "\x1b_Ga=T,U=1,i=173,f=100,c=7,r=1,q=2,m=1;") {
		t.Errorf("first chunk header: %q", msg[:60])
	}
	if n := strings.Count(msg, "\x1b_G"); n != 2 {
		t.Errorf("chunks = %d, want 2", n)
	}
	if !strings.Contains(msg, "\x1b_Gq=2,m=0;") || !strings.HasSuffix(msg, "\x1b\\") {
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
	if got, want := pixelBarAt(1_800_000_000)(0.5, 0.5, 0, pal), dayBar(0.5, 0.5, 0, pal); got != want {
		t.Errorf("pixelBar without colour = %q, want the text bar %q", got, want)
	}
}

func TestUploadFailsOnMissingTTY(t *testing.T) {
	if err := upload("/nonexistent/tty", []byte("x")); err == nil {
		t.Error("upload to a missing tty succeeded")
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
		if got := pixelBarAt(s.at)(s.used, 0.5, 0, pal); got != placeholders() {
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

func clearPixelEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"TERM_PROGRAM", "TERM", "TMUX", "STY", "ZELLIJ", "HERDR_SESSION", "NVIM", "VIM_TERMINAL", "INSIDE_EMACS", "DVTM", "CCPOOL_PIXELS", "CCPOOL_BAR_COLOR"} {
		t.Setenv(k, "")
	}
	t.Setenv("CCPOOL_HOME", t.TempDir())
}

func TestPixelsApprovedTerminals(t *testing.T) {
	clearPixelEnv(t)
	t.Setenv("TERM_PROGRAM", "herdr")
	t.Setenv("HERDR_SESSION", "s")
	if _, st := Pixels(); st != PixelUntested {
		t.Fatalf("herdr before approval = %v, want untested", st)
	}
	if err := ApprovePixelTerminal("herdr"); err != nil {
		t.Fatal(err)
	}
	if err := ApprovePixelTerminal("herdr"); err != nil {
		t.Fatal(err)
	}
	if got := approvedTerms(); len(got) != 1 {
		t.Errorf("approved = %v, want one entry", got)
	}
	if _, st := Pixels(); st != PixelApproved {
		t.Errorf("herdr after approval = %v, want approved", st)
	}
	t.Setenv("TERM_PROGRAM", "rex")
	if key, st := Pixels(); key != "herdr" || st != PixelApproved {
		t.Errorf("rex inside approved herdr = %q %v, want herdr approved", key, st)
	}
}

func TestPixelsTmuxIsProbedNotBlocked(t *testing.T) {
	clearPixelEnv(t)
	t.Setenv("TERM_PROGRAM", "tmux")
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	if _, st := Pixels(); st != PixelUntested {
		t.Errorf("tmux = %v, want untested", st)
	}
}

func TestPixelsKittyByTerm(t *testing.T) {
	clearPixelEnv(t)
	t.Setenv("TERM", "xterm-kitty")
	if key, _ := Pixels(); key != "kitty" {
		t.Errorf("key = %q, want kitty", key)
	}
}

func TestKittyReplyOK(t *testing.T) {
	cases := []struct {
		reply string
		want  bool
	}{
		{"\x1b_Gi=31;OK\x1b\\\x1b[?62;22c", true},
		{"\x1b[?62;22c", false},
		{"\x1b_Gi=31;ENOTSUPPORTED:no\x1b\\\x1b[?62c", false},
	}
	for _, c := range cases {
		if got := kittyReplyOK([]byte(c.reply)); got != c.want {
			t.Errorf("kittyReplyOK(%q) = %v, want %v", c.reply, got, c.want)
		}
	}
}

func TestPixelSetupDryRunNeverProbes(t *testing.T) {
	clearPixelEnv(t)
	t.Setenv("TERM_PROGRAM", "wezterm")
	var b bytes.Buffer
	PixelSetup(false, &b)
	if !strings.Contains(b.String(), "untested in wezterm") || strings.Contains(b.String(), "checking") {
		t.Errorf("dry run output: %q", b.String())
	}
	if _, err := os.Stat(paths.PixelTerminals()); err == nil {
		t.Error("dry run wrote the approvals file")
	}
}

func TestTermKeyNamesTheInnermostLayer(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"kitty launched from iTerm", map[string]string{"TERM_PROGRAM": "iTerm.app", "TERM": "xterm-kitty"}, "kitty"},
		{"ghostty inside zellij", map[string]string{"TERM_PROGRAM": "ghostty", "ZELLIJ": "0"}, "zellij"},
		{"rex inside screen", map[string]string{"TERM_PROGRAM": "rex", "STY": "1.pts"}, "screen"},
		{"tmux inside herdr", map[string]string{"TERM_PROGRAM": "tmux", "TMUX": "x", "HERDR_SESSION": "s"}, "tmux"},
		{"plain rex", map[string]string{"TERM_PROGRAM": "rex"}, "rex"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clearPixelEnv(t)
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			if got := termKey(); got != c.want {
				t.Errorf("termKey() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestApprovalsKeepNamesWithSpaces(t *testing.T) {
	clearPixelEnv(t)
	if err := ApprovePixelTerminal("my term"); err != nil {
		t.Fatal(err)
	}
	if err := ApprovePixelTerminal("my term"); err != nil {
		t.Fatal(err)
	}
	if got := approvedTerms(); len(got) != 1 || got[0] != "my term" {
		t.Errorf("approved = %q, want [my term]", got)
	}
}

func TestProbeDone(t *testing.T) {
	const ok, da1 = "\x1b_Gi=31;OK\x1b\\", "\x1b[?62;22c"
	cases := []struct {
		name  string
		reply string
		quiet int
		want  bool
	}{
		{"OK before DA1 keeps reading", ok, 0, false},
		{"OK then DA1 is done", ok + da1, 0, true},
		{"DA1 only waits for a late OK", da1, lateTicks - 1, false},
		{"DA1 then quiet long enough", da1, lateTicks, true},
		{"nothing yet", "", lateTicks, false},
	}
	for _, c := range cases {
		if got := probeDone([]byte(c.reply), c.quiet); got != c.want {
			t.Errorf("%s: probeDone = %v, want %v", c.name, got, c.want)
		}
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
