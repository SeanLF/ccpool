package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const hotPathBudget = time.Second

var (
	buildOnce sync.Once
	builtBin  string
	buildErr  error
)

func ccpoolBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "ccpool-bin-")
		if err != nil {
			buildErr = err
			return
		}
		builtBin = filepath.Join(dir, "ccpool")
		out, err := exec.Command("go", "build", "-o", builtBin, ".").CombinedOutput()
		if err != nil {
			buildErr = fmt.Errorf("go build: %v\n%s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatal(buildErr)
	}
	return builtBin
}

func statuslinePayload(now time.Time) string {
	return fmt.Sprintf(`{"session_id":"s1","model":{"id":"claude-opus-5-5","display_name":"Opus"},`+
		`"context_window":{"used_percentage":40,"context_window_size":1000000},"transcript_path":"/nonexistent",`+
		`"rate_limits":{"seven_day":{"used_percentage":50,"resets_at":%d},"five_hour":{"used_percentage":20,"resets_at":%d}}}`,
		now.Add(48*time.Hour).Unix(), now.Add(2*time.Hour).Unix())
}

func TestHotPathFinishesFastOnHostileInput(t *testing.T) {
	bin := ccpoolBinary(t)
	now := time.Now()
	good := statuslinePayload(now)
	hook := `{"session_id":"s1","hook_event_name":"PostToolUse","transcript_path":"/nonexistent"}`
	junk := strings.Repeat("\xff{[\"", 4<<20)

	cases := []struct {
		name  string
		env   []string
		stdin string
		setup func(home string)
	}{
		{name: "ccusage hangs", env: []string{"CCPOOL_CCUSAGE_CMD=sleep 3"}, stdin: good},
		{name: "huge work-day range", env: []string{"CCPOOL_PACE_PROFILE=weekdays", "CCPOOL_WORK_DAYS=0-2000000000"}, stdin: good},
		{name: "huge hour weights", env: []string{"CCPOOL_HOUR_WEIGHTS=" + strings.Repeat("1,", 1<<14)}, stdin: good},
		{name: "oversized junk stdin", stdin: junk},
		{name: "empty stdin", stdin: ""},
		{name: "pixel bar on a graphics terminal", env: []string{"TERM_PROGRAM=rex"}, stdin: good},
		{name: "corrupt store", stdin: good, setup: func(home string) {
			_ = os.MkdirAll(filepath.Join(home, ".ccpool"), 0o755)
			_ = os.WriteFile(filepath.Join(home, ".ccpool", "ccpool.db"), bytes.Repeat([]byte("not sqlite "), 1000), 0o644)
		}},
	}
	for _, c := range cases {
		for _, cmd := range []string{"statusline", "warn"} {
			t.Run(cmd+"/"+c.name, func(t *testing.T) {
				home, err := os.MkdirTemp("", "ccpool-hotpath-")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.RemoveAll(home) })
				if cmd == "warn" {
					prime := exec.Command(bin, "statusline")
					prime.Env = hermeticEnv(home)
					prime.Stdin = strings.NewReader(good)
					if out, err := prime.CombinedOutput(); err != nil {
						t.Fatalf("priming the store: %v\n%s", err, out)
					}
				}
				if c.setup != nil {
					c.setup(home)
				}
				stdin := c.stdin
				if cmd == "warn" && stdin == good {
					stdin = hook
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*hotPathBudget)
				defer cancel()
				p := exec.CommandContext(ctx, bin, cmd)
				p.Env = append(hermeticEnv(home), c.env...)
				p.Stdin = strings.NewReader(stdin)
				var stderr bytes.Buffer
				p.Stderr = &stderr
				start := time.Now()
				err = p.Run()
				took := time.Since(start)
				if took > hotPathBudget {
					t.Errorf("took %v, budget %v", took.Round(time.Millisecond), hotPathBudget)
				}
				if err != nil {
					t.Errorf("exit: %v; stderr: %.300s", err, stderr.String())
				}
				if s := stderr.String(); strings.Contains(s, "panic") || strings.Contains(s, "goroutine ") {
					t.Errorf("panicked: %.500s", s)
				}
			})
		}
	}
}

func hermeticEnv(home string) []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if k == "HOME" || strings.HasPrefix(k, "CCPOOL_") || strings.HasPrefix(k, "USAGE_") || strings.HasPrefix(k, "CLAUDE") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "HOME="+home, "CCPOOL_CCUSAGE_CMD=false")
}
