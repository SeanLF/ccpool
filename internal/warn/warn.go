package warn

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/SeanLF/ccpool/internal/profile"

	cfgfile "github.com/SeanLF/ccpool/internal/config"
	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/fmtx"
	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/settings"
	"github.com/SeanLF/ccpool/internal/store"
)

type sig struct {
	key      string
	throttle int64
	text     string
}

type config struct {
	stale, throttle, ctxThrottle  int64
	ctxWarn, ctxWarnLeft, sesWarn float64
	rules                         pool.Rules
	tmp                           string
}

func load() config {
	return config{
		stale:       env.Int64("CCPOOL_WARN_STALE_SECS", 3600),
		throttle:    env.Int64("CCPOOL_WARN_THROTTLE_SECS", 1800),
		ctxThrottle: env.Int64("CCPOOL_WARN_CTX_THROTTLE_SECS", 600),
		ctxWarn:     env.Float("CCPOOL_WARN_CTX_PCT", 85),
		ctxWarnLeft: float64(env.Int64("CCPOOL_WARN_CTX_LEFT", 30000)),
		sesWarn:     env.Float("CCPOOL_WARN_5H_PCT", 85),
		rules:       settings.Rules(),
		tmp:         tmpDir(),
	}
}

func Hook(now int64) {
	defer func() { _ = recover() }()

	if !cfgfile.HooksEnabled() {
		return
	}

	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		return
	}
	payload := rb.ParseObject(raw)
	if payload == nil {
		payload = map[string]any{}
	}
	if out := Run(payload, now); out != "" {
		fmt.Println(out)
	}
}

func Run(payload map[string]any, now int64) string {
	defer func() { _ = recover() }()

	s, _ := store.Open()
	if s != nil {
		defer s.Close()
	}
	snaps := store.LoadSnapshots(s)
	if len(snaps) == 0 {
		return ""
	}
	event := "UserPromptSubmit"
	if e, ok := payload["hook_event_name"].(string); ok {
		event = e
	}
	sid, _ := payload["session_id"].(string)

	cfg := load()
	return emit(cfg, signals(cfg, snaps, sid, now), event, sid, now)
}

func signals(cfg config, snaps []map[string]any, sessionID string, now int64) []sig {
	var out []sig

	if age, ok := pool.DataAge(snaps, now); ok && age <= cfg.stale {
		if wk, ok := pool.GetWindow(snaps, "seven_day", now, pool.Week+86400); ok {
			prof := settings.Profile()
			p := pool.GetPace(prof, wk.Used, wk.Reset, now)
			if cfg.rules.PaceWarn(p) {
				out = append(out, sig{"pace", cfg.throttle, paceText(wk.Used, p, prof)})
			}
		}
		if fh, ok := pool.GetWindow(snaps, "five_hour", now, 6*3600); ok && fh.Used >= cfg.sesWarn {
			out = append(out, sig{"session", cfg.throttle, sessionText(fh, now)})
		}
	}

	if own := findSession(snaps, sessionID); own != nil {
		capturedAt, capOK := rb.Num(own["captured_at"])
		cw, cwOK := own["context_window"].(map[string]any)
		if capOK && now-int64(capturedAt) <= cfg.stale && cwOK {
			if ctx, ok := rb.Num(cw["used_percentage"]); ok && ctx >= 0 && ctx <= 100 && ctxNear(cfg, ctx, cw) {
				out = append(out, sig{"ctx", cfg.ctxThrottle, ctxText(ctx, cw)})
			}
		}
	}
	return out
}

func findSession(snaps []map[string]any, sessionID string) map[string]any {
	if sessionID == "" {
		return nil
	}
	for _, d := range snaps {
		if s, ok := d["session_id"].(string); ok && s == sessionID {
			return d
		}
	}
	return nil
}

func ctxLeft(ctx float64, cw map[string]any) (float64, bool) {
	size, ok := rb.Num(cw["context_window_size"])
	if !ok || size <= 0 {
		return 0, false
	}
	return size * (100 - ctx) / 100.0, true
}

func ctxNear(cfg config, ctx float64, cw map[string]any) bool {
	if left, ok := ctxLeft(ctx, cw); ok {
		return left <= cfg.ctxWarnLeft
	}
	return ctx >= cfg.ctxWarn
}

func paceText(used float64, p pool.Pace, prof profile.Config) string {
	frame := "24/7"
	if prof.Scheduled() {
		frame = "in your work hours"
	}
	return fmt.Sprintf(
		"[usage-pace] The weekly pool is %d%% used. Pace is %d%% now, %s, so you are %d points ahead. "+
			"It resets in %s. This is a pace signal, not an order to stop. If finishing the current task "+
			"costs less than a handover, finish it: a new session must rebuild the context. If you stop, "+
			"commit the work that is done and do not write handover documents. In an unattended run, stop "+
			"at a clean checkpoint before the limit, not when you pass pace. Run `ccpool check` before you "+
			"start a large new task.",
		rb.RoundToInt(used), rb.RoundToInt(p.ElapsedPct), frame, rb.RoundToInt(p.Delta), fmtx.Dur(p.ToReset),
	)
}

func sessionText(fh pool.Window, now int64) string {
	return fmt.Sprintf(
		"[usage-session] The 5h window is %d%% used and resets in %s. Claude Code pauses this session "+
			"soon. Finish or save the current step before the pause. If the weekly pool has room, this is "+
			"a short wait: do not stop for the week.",
		rb.RoundToInt(fh.Used), fmtx.Dur(fh.Reset-now),
	)
}

func ctxText(ctx float64, cw map[string]any) string {
	where := "its context window"
	if size := sizeStr(cw["context_window_size"]); size != "" {
		where = "the " + size + " context window"
	}
	room := ""
	if left, ok := ctxLeft(ctx, cw); ok && left > 0 {
		room = " (~" + fmtx.Size(left) + " left)"
	}
	return fmt.Sprintf(
		"[context] This session uses %d%% of %s%s. Automatic compaction starts soon. Save important "+
			"state now. At a clean point, run /compact so that compaction does not cut a task in the middle.",
		rb.RoundToInt(ctx), where, room,
	)
}

func emit(cfg config, sigs []sig, event, sessionID string, now int64) string {
	if len(sigs) == 0 {
		return ""
	}
	key := sanitizeKey(sessionID)

	var fire []sig
	for _, w := range sigs {
		if event == "PostToolUse" && now-readMarker(cfg, w, key) < w.throttle {
			continue
		}
		fire = append(fire, w)
	}
	for _, w := range fire {
		writeMarker(cfg, w, key, now)
	}
	if len(fire) == 0 {
		return ""
	}

	texts := make([]string, len(fire))
	for i, w := range fire {
		texts[i] = w.text
	}
	text := strings.Join(texts, "\n")

	if event != "PostToolUse" {
		return text
	}
	return hookJSON(text)
}

func hookJSON(text string) string {
	type inner struct {
		HookEventName     string `json:"hookEventName"`
		AdditionalContext string `json:"additionalContext"`
	}
	payload := struct {
		HookSpecificOutput inner `json:"hookSpecificOutput"`
	}{inner{"PostToolUse", text}}

	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(payload); err != nil {
		return ""
	}
	return strings.TrimRight(b.String(), "\n")
}

var keyUnsafe = regexp.MustCompile(`[^\w.-]`)

func sanitizeKey(sessionID string) string {
	if sessionID == "" {
		sessionID = "global"
	}
	return keyUnsafe.ReplaceAllString(sessionID, "")
}

func marker(cfg config, s sig, key string) string {
	return filepath.Join(cfg.tmp, "claude-"+s.key+"-"+key)
}

func readMarker(cfg config, s sig, key string) int64 {
	b, err := os.ReadFile(marker(cfg, s, key))
	if err != nil {
		return 0
	}
	return int64(rb.ToI(string(b)))
}

func writeMarker(cfg config, s sig, key string, now int64) {
	_ = os.WriteFile(marker(cfg, s, key), []byte(strconv.FormatInt(now, 10)), 0o644)
}

func tmpDir() string {
	if v := os.Getenv("TMPDIR"); v != "" {
		return v
	}
	return "/tmp"
}

func sizeStr(v any) string {
	if f, ok := rb.Num(v); ok {
		return fmtx.Size(f)
	}
	return ""
}
