#!/usr/bin/env bash
# Stage deterministic fixture data for the demo screenshots, so they render FIXED numbers and never touch
# (or leak) your real ~/.ccpool. Source it -- it exports the hermetic CCPOOL_* env and puts a
# freshly-built ccpool on PATH. Regenerate them with `make demo`. (Needs sqlite3 to seed the store.)
set -eu
here="$(cd "$(dirname "${BASH_SOURCE[0]:-$0}")" && pwd)"
repo="$(cd "$here/.." && pwd)"
data="$(mktemp -d /tmp/ccpool-demo.XXXXXX)" # private (0700), and no home path in the recordings

now=$(date +%s)
reset=$((now + 4 * 86400)) # ~4 days to the weekly reset

# Isolate ALL ccpool state in a fresh SQLite store in a private temp dir, and run a freshly-built binary so the
# demo matches the current code. ccpool-owned state is the DB (history + snapshots + kv caches).
export CCPOOL_HOME="$data"
export CCPOOL_DB="$data/ccpool.db"
export CCPOOL_SETTINGS="$data/settings.json" # empty -> `init` shows a full fresh-wiring diff
export CCPOOL_SKILLS_DIR="$data/skills" # never read the real ~/.claude/skills
# vhs inherits the recording shell's env, so run from a kitty, Ghostty or Rex pane it would print image
# placeholders that vhs's terminal can't draw. Drop the variables that name the outer terminal, so the
# recording sees vhs's own terminal. (Not CCPOOL_PIXELS=0: `init` would print that it's set.)
unset TERM_PROGRAM TERM_PROGRAM_VERSION TMUX STY ZELLIJ HERDR_SESSION HC_TERMINAL_ID
( cd "$repo" && go build -o "$data/ccpool" . )
export PATH="$data:$PATH"

# the demo payload the statusline reads on stdin
cat > "$data/payload.json" <<JSON
{"session_id":"demo","context_window":{"used_percentage":38,"context_window_size":200000},"prompt_cache":{"caching_observed":true,"warm":true,"ttl":"1h","expires_at":$((now + 3240))},"rate_limits":{"five_hour":{"used_percentage":22,"resets_at":$((now + 7200))},"seven_day":{"used_percentage":47,"resets_at":$reset}}}
JSON

# Prime the store: one render captures the snapshot, creates the schema, and writes the first history
# row (wk 47 @ now). Fail-open, so a hiccup here doesn't abort the demo.
# Touch the warm-up throttle first, so the render doesn't fork a detached calibration (ccusage via
# npx) that holds the DB while the seed below writes to it ("database is locked").
touch "$data/calib.warming"
ccpool statusline < "$data/payload.json" > /dev/null 2>&1 || true

# Seed the rest directly into the store's tables (sqlite3, a demo-only dev dependency): two earlier
# weekly points so the run is monotonic (30 -> 40 -> 47) and burn/runway project, plus a warm $/1%
# calibration so the $ shows immediately (ccusage isn't available in the sandbox to compute it).
sqlite3 "$CCPOOL_DB" <<SQL
.timeout 5000
INSERT INTO history (t, wk, wk_reset) VALUES ($((now - 36000)), 30, $reset), ($((now - 18000)), 40, $reset);
INSERT OR REPLACE INTO kv (key, value, updated_at) VALUES ('calibration', '{"dpp":26.0,"at":$now}', $now);
SQL
