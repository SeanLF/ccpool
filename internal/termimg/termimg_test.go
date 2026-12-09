package termimg

import (
	"bytes"
	"errors"
	"os"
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
		{"ghostty", map[string]string{"TERM_PROGRAM": "ghostty", "TERM": "xterm-ghostty"}, true},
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
			if v, ok := c.env["TERM"]; ok {
				t.Setenv("TERM", v)
			}
			if got := OK(); got != c.want {
				t.Errorf("OK() = %v, want %v", got, c.want)
			}
		})
	}
}

func TestKittyUploadChunks(t *testing.T) {
	msg := string(Upload(173, 7, bytes.Repeat([]byte{7}, 5000)))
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
	p := Placeholders(173, 7)
	if n := strings.Count(p, "\U0010EEEE"); n != 7 {
		t.Errorf("cells = %d, want %d", n, 7)
	}
	if !strings.HasPrefix(p, "\x1b[38;5;173m") || !strings.HasSuffix(p, "\x1b[39m") {
		t.Errorf("placeholders not coloured with the image id: %q", p)
	}
}

func TestUploadFailsOnMissingTTY(t *testing.T) {
	if err := Send("/nonexistent/tty", []byte("x")); err == nil {
		t.Error("send to a missing tty succeeded")
	}
}

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"TERM_PROGRAM", "TERM", "TMUX", "STY", "ZELLIJ", "HERDR_SESSION", "NVIM", "VIM_TERMINAL", "INSIDE_EMACS", "DVTM", "CCPOOL_PIXELS", "CCPOOL_BAR_COLOR", "VTE_VERSION", "KONSOLE_VERSION", "HC_TERMINAL_ID"} {
		t.Setenv(k, "")
	}
	t.Setenv("CCPOOL_HOME", t.TempDir())
}

func TestPixelsApprovedTerminals(t *testing.T) {
	clearEnv(t)
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("TERM_PROGRAM", "herdr")
	t.Setenv("HERDR_SESSION", "s")
	if _, st := Detect(); st != Untested {
		t.Fatalf("herdr before approval = %v, want untested", st)
	}
	if err := Approve("herdr"); err != nil {
		t.Fatal(err)
	}
	if err := Approve("herdr"); err != nil {
		t.Fatal(err)
	}
	if got := approved(); len(got) != 1 {
		t.Errorf("approved = %v, want one entry", got)
	}
	if _, st := Detect(); st != Approved {
		t.Errorf("herdr after approval = %v, want approved", st)
	}
	t.Setenv("TERM_PROGRAM", "rex")
	if key, st := Detect(); key != "herdr" || st != Approved {
		t.Errorf("rex inside approved herdr = %q %v, want herdr approved", key, st)
	}
}

func TestPixelsTmuxIsProbedNotBlocked(t *testing.T) {
	clearEnv(t)
	t.Setenv("TERM_PROGRAM", "tmux")
	t.Setenv("TMUX", "/tmp/tmux-1/default,1,0")
	if _, st := Detect(); st != Untested {
		t.Errorf("tmux = %v, want untested", st)
	}
}

func TestPixelsKittyByTerm(t *testing.T) {
	clearEnv(t)
	t.Setenv("TERM", "xterm-kitty")
	if key, _ := Detect(); key != "kitty" {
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
		{"plain rex", map[string]string{"TERM_PROGRAM": "rex", "TERM": "xterm-256color"}, "rex"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clearEnv(t)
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
	clearEnv(t)
	t.Setenv("TERM", "xterm-256color")
	if err := Approve("my term"); err != nil {
		t.Fatal(err)
	}
	if err := Approve("my term"); err != nil {
		t.Fatal(err)
	}
	if got := approved(); len(got) != 1 || got[0] != "my term" {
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

func TestCleanAnswerDropsLateReplies(t *testing.T) {
	cases := map[string]string{
		"y":                                "y",
		" Yes ":                            "yes",
		"\x1b_Gi=31;OK\x1b\\y":             "y",
		"\x1b[?62;22cy":                    "y",
		"\x1b_Gi=31;OK\x1b\\\x1b[?62;22cy": "y",
		"n":                                "n",
	}
	for in, want := range cases {
		if got := cleanAnswer(in); got != want {
			t.Errorf("cleanAnswer(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTermKeyRejectsControlCharacters(t *testing.T) {
	clearEnv(t)
	t.Setenv("TERM_PROGRAM", "foo\ntmux")
	if got := termKey(); got != "" {
		t.Errorf("termKey() = %q, want empty", got)
	}
}

func TestTermKeyDistrustsInheritedTermProgram(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"alacritty opened from ghostty", map[string]string{"TERM_PROGRAM": "ghostty", "TERM": "alacritty"}, ""},
		{"gnome terminal opened from rex", map[string]string{"TERM_PROGRAM": "rex", "TERM": "xterm-256color", "VTE_VERSION": "7600"}, ""},
		{"konsole opened from rex", map[string]string{"TERM_PROGRAM": "rex", "KONSOLE_VERSION": "230804"}, ""},
		{"real ghostty", map[string]string{"TERM_PROGRAM": "ghostty", "TERM": "xterm-ghostty"}, "ghostty"},
		{"ghostty opened from gnome terminal", map[string]string{"TERM_PROGRAM": "ghostty", "TERM": "xterm-ghostty", "VTE_VERSION": "7600"}, "ghostty"},
		{"xterm-256color terminal opened from ghostty", map[string]string{"TERM_PROGRAM": "ghostty", "TERM": "xterm-256color"}, ""},
		{"real rex", map[string]string{"TERM_PROGRAM": "rex", "TERM": "xterm-256color"}, "rex"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clearEnv(t)
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			if got := termKey(); got != c.want {
				t.Errorf("termKey() = %q, want %q", got, c.want)
			}
		})
	}
}

func TestPlaceholdersNeverIndexPastTheMarks(t *testing.T) {
	if got := strings.Count(Placeholders(1, 99), "\U0010EEEE"); got != len(marks) {
		t.Errorf("placeholders = %d, want %d", got, len(marks))
	}
}

func TestApprovalIsBoundToTERM(t *testing.T) {
	clearEnv(t)
	t.Setenv("TERM_PROGRAM", "WezTerm")
	t.Setenv("TERM", "xterm-256color")
	if err := Approve("wezterm"); err != nil {
		t.Fatal(err)
	}
	if _, st := Detect(); st != Approved {
		t.Fatalf("wezterm = %v, want approved", st)
	}
	t.Setenv("TERM", "alacritty")
	if _, st := Detect(); st != Untested {
		t.Errorf("alacritty opened from wezterm = %v, want untested", st)
	}
}

func TestApproveRefusesControlCharactersInTERM(t *testing.T) {
	clearEnv(t)
	t.Setenv("TERM", "xterm\x1b")
	if err := Approve("wezterm"); !errors.Is(err, errBadTERM) {
		t.Fatalf("Approve = %v, want errBadTERM", err)
	}
	if _, err := os.Stat(paths.PixelTerminals()); !os.IsNotExist(err) {
		t.Errorf("approvals file written: %v", err)
	}
}

func TestUntaggedApprovalsAreIgnored(t *testing.T) {
	clearEnv(t)
	t.Setenv("TERM", "xterm-256color")
	if err := os.WriteFile(paths.PixelTerminals(), []byte("wezterm\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := approved(); len(got) != 0 {
		t.Errorf("approved = %q, want none", got)
	}
}

func TestApproveRefusesEmptyTERM(t *testing.T) {
	clearEnv(t)
	if err := Approve("wezterm"); !errors.Is(err, errBadTERM) {
		t.Fatalf("Approve = %v, want errBadTERM", err)
	}
	if _, err := os.Stat(paths.PixelTerminals()); !os.IsNotExist(err) {
		t.Errorf("approvals file written: %v", err)
	}
	if err := os.WriteFile(paths.PixelTerminals(), []byte("wezterm\t\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := approved(); len(got) != 0 {
		t.Errorf("empty tag approved %q with TERM unset", got)
	}
	if err := Approve(""); err != nil {
		t.Errorf("Approve(\"\") = %v, want nil", err)
	}
}

func TestApprovalWithPaddedTERMRoundTrips(t *testing.T) {
	clearEnv(t)
	t.Setenv("TERM", "xterm-256color ")
	if err := Approve("wezterm"); err != nil {
		t.Fatal(err)
	}
	if got := approved(); len(got) != 1 || got[0] != "wezterm" {
		t.Errorf("approved = %q, want [wezterm]", got)
	}
}

func TestApprovalToleratesCRLF(t *testing.T) {
	clearEnv(t)
	t.Setenv("TERM", "xterm-256color")
	if err := os.WriteFile(paths.PixelTerminals(), []byte("wezterm\txterm-256color\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := approved(); len(got) != 1 || got[0] != "wezterm" {
		t.Errorf("approved = %q, want [wezterm]", got)
	}
}

func TestHerdrAppIsBuiltInAndTheTUIIsChecked(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		wantKey string
		want    State
	}{
		{"herdr app", map[string]string{"TERM_PROGRAM": "ghostty", "TERM": "xterm-256color", "HC_TERMINAL_ID": "t3"}, "herdr-app", Builtin},
		{"herdr tui", map[string]string{"TERM_PROGRAM": "herdr", "HERDR_SESSION": "s"}, "herdr", Untested},
		{"gnome terminal opened from the herdr app", map[string]string{"TERM_PROGRAM": "ghostty", "HC_TERMINAL_ID": "t3", "VTE_VERSION": "7600"}, "", Blocked},
		{"alacritty opened from the herdr app", map[string]string{"TERM_PROGRAM": "ghostty", "HC_TERMINAL_ID": "t3", "TERM": "alacritty"}, "", Blocked},
		{"real ghostty", map[string]string{"TERM_PROGRAM": "ghostty", "TERM": "xterm-ghostty"}, "ghostty", Builtin},
		{"ghostty name with generic TERM and no herdr core", map[string]string{"TERM_PROGRAM": "ghostty", "TERM": "xterm-256color"}, "", Blocked},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("TERM", "xterm-256color")
			t.Setenv("HC_TERMINAL_ID", "")
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			if key, st := Detect(); key != c.wantKey || st != c.want {
				t.Errorf("Detect() = %q %v, want %q %v", key, st, c.wantKey, c.want)
			}
		})
	}
}

func TestPaddedTERMDetectsTheSameAsTrimmed(t *testing.T) {
	clearEnv(t)
	t.Setenv("TERM_PROGRAM", "ghostty")
	t.Setenv("TERM", "xterm-ghostty ")
	if key, st := Detect(); key != "ghostty" || st != Builtin {
		t.Errorf("Detect() = %q %v, want ghostty builtin", key, st)
	}
}
