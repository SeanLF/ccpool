# Changelog

All notable changes to ccpool are documented here. Format: [Keep a Changelog][kac]; ccpool aims
to follow [Semantic Versioning][semver] once it reaches 1.0 (majors reserved for output-contract /
exit-code breaks).

Pre-1.0: the API and output are still settling — expect the internals to change even where
behaviour doesn't.

## [Unreleased]

## [0.5.2] - 2026-12-22

### Changed

- The image bar separates "behind" from "not yet". Every day up to today with budget left has the
  same faded background, so up to the pill, faded is what you could have used by now; a dot is a day
  still to come. Before, only today and a partly used day were faded, at two strengths, and unused
  days before today were dashes. The text bar is unchanged.

### Fixed

- `rhythm`, and the pace `init` saves, count each message in the hour your clock showed when you sent
  it. For about a month after a daylight-saving change, older messages were counted an hour off; in
  half-hour time zones such as India's, about half of all messages were, all year. If `init` saved
  your work hours for you, check them with `ccpool config show`.
- When a step of `ccpool init` fails, the closing message names the file. It suggests
  `--replace-statusline` only for the statusLine, and the dry run no longer tells you to fix an
  unreadable `~/.ccpool/ccpool.json` first: `--apply` sets up the rest without it.
- SQLite is built with the exact support libraries its authors test it with (`modernc.org/libc`
  v1.80.1 and `modernc.org/memory` v1.12.1). 0.5.0 and 0.5.1 shipped newer ones, which SQLite's Go
  package warns against for `libc`. No problem from this is known.

## [0.5.1] - 2026-12-11

### Fixed

- The image bar reads in light themes. The pace mark was dark, light and dark stripes, which on a
  white background showed as two black lines; it is now a white pill with a black border, wider
  than today's column, so it reads on light and dark backgrounds alike. The grey fill and today's
  track are darker, so they no longer fade out on white, and days still to come are round dots.

## [0.5.0] - 2026-12-10

### Changed

- The week turns red only when the pace warning fires (more than 3 points ahead, over 12 hours to
  the reset). The week % and the under-pace figure are dim again, as the rest of the line is. The
  red starts faint at the warning and deepens as you pull further ahead, and the pace tick has
  thicker dark edges so it stays visible on a filled day.
- `status`, `check` and `rhythm` use plain words: one meaning per word ("weekly pool" for what you
  can use, "week" for time, "rate" for how fast you use it), short sentences, and no jargon. `rhythm`
  no longer shows the `R` score; it says which pace fits you and how to save it.
- `ccpool init` shows the settings it saves to `~/.ccpool/ccpool.json` (clock, and the work rhythm
  it detected from your Claude Code history) in the same plan as the hooks, with the reason for
  each, instead of a JSON dump that pointed at a second command.
- The week is 7 day cells again, each filled to one of 8 heights, so you can see how much of today's
  share is left. Empty cells you can still spend today are a dim `▁`; later days are `·`. Over pace,
  only the overage is red, and its shade deepens with how far over you are.
- In the image, today's column has a faint track behind it, so you can see how much of today is
  left, and days still to come are larger dots. A partly used day gets the same track above its
  fill, so it reads as a share not yet used up rather than a shorter day.
- A corrupt or absurd weekly percentage shows as `>999%`, and a negative one as `0%`, instead of
  a long or overflowed number.
- When Claude Code sends no weekly reset time, the week shows only its percentage: with no
  reset there is no "today" to split the bar on.
- In Rex, Ghostty and the Herdr app, the week is drawn as a small image: exact heights,
  with today's column split at the pace line. In any other terminal, run `ccpool init --apply`
  once: it checks whether the terminal can show the image and turns it on if you confirm you see
  it. Terminals inside tmux, Zellij, screen or the Herdr TUI are checked as that multiplexer,
  so the image shows only if it passes. kitty needs the check too, since only 0.28 and later can
  show it.
  `CCPOOL_PIXELS=0` turns the image off.

## [0.4.1] - 2026-10-30

### Fixed

- `ccpool check` on a plan with no 5h limit (ultra, formerly Max 20x) no longer prints a SESSION
  line claiming your snapshots predate the last reset, or "session unknown" in the verdict. It
  leaves the 5h window out entirely, so agents reading `check` each loop don't spend tokens on it.

## [0.4.0] - 2026-09-24

### Changed

- The statusline is quieter and easier to read cold. Everything is dim while it's fine; a value
  lights up (yellow, then red) only when it needs you:
  `ctx 50% 1M · cache 06m left · 5h-ses 41% ↻2h10m · wk ████▂·· 60% +3↑ ↻3d01h`.
  Most fields keep a fixed width, so segments stay put as values count down.
- The week is now 7 cells, each a day's worth, filled in order as you use it, instead of a wide
  bar. Use past pace turns red and `+N↑` says by how many points, using the same verdict as
  `ccpool status` and the `warn` hook, under every pace profile. The weekly % no longer turns
  yellow/red at 75/90% on its own: 97% used an hour before reset is fine.
- The prompt-cache countdown comes from Claude Code's own `prompt_cache` field (Claude Code 2.1.251
  or newer; older versions show no cache segment) and is always shown, dim until under 15 minutes.
- Labels say what they are: `5h-ses` (was `ses`), `↻` before reset countdowns, `cache 06m left`.
- `CCPOOL_BAR_COLOR` still overrides the week cells; the default is now dim rather than teal.
- Built against SQLite 3.53.4 (`modernc.org/sqlite` v1.59.0), which includes upstream's fix for a
  journal-rollback data-corruption bug in the store that holds ccpool's history.

### Removed

- The `$` from the statusline and from `--embed` (now `pool 45% +2↑`). Readers took it for money
  spent rather than value left; `ccpool status` still shows it. If you parse `--embed` output
  rather than display it, the `$` field is gone.
- `day N%` from the statusline.
- The statusline no longer reads `COLUMNS`; its width is fixed.

## [0.3.1] - 2026-08-24

### Fixed

- Homebrew casks declare the macOS floor as `depends_on macos: :ventura`. The string form Homebrew
  deprecated made every `brew` command touching the tap print a warning. Same requirement (`>= 13`),
  no change to what installs.

## [0.3.0] - 2026-08-21

### Changed

- Built with **Go 1.27**. macOS builds now require **13 Ventura or newer**, because Go 1.27 dropped
  macOS 12 support. Homebrew declines the install on an older macOS rather than delivering a binary
  that cannot start. There is no supported path on macOS 12: `go.mod` requires Go 1.27, and Go 1.27
  needs macOS 13 to run. v0.2.1 remains available for Monterey.
- `ccpool review` is a few percent slower (209ms -> 214ms on its default 7-day window against a
  387k-message corpus), because Go 1.27 re-backed `encoding/json` with the slower-for-our-shape v2
  engine. Measured and accepted; see `docs/DECISIONS.md`. No other command is affected.

## [0.2.1] - 2026-07-20

### Changed

- `ccpool review` and `ccpool rhythm` now fan their transcript scan out across the CPU cores instead of
  walking `~/.claude/projects` on a single thread, and reject non-matching lines on the raw bytes rather
  than allocating a string (and, for `rhythm`, a regex match) per line. On a multi-GB corpus this takes
  `review` from ~0.95s to ~0.2s at the default 7-day window (~3.7s to ~0.7s at 30 days) and `rhythm`
  from ~1.5s to ~0.2s, fast enough to run interactively without a visible stall. Output is unchanged,
  byte-for-byte: `review` merges its per-file tallies in walk order so the turns-descending tie-break
  keeps the same first-seen model order, and both stay verified against the golden conformance suite.

### Changed

- The weekly `$/1%` calibration now reconstructs each reset window as a monotonic running-max, clipped
  at the reset epoch, over the last few windows (`CCPOOL_CALIB_WINDOWS`, default 3) rather than all of
  history. This corrects a large under-count: concurrent multi-session reads were creating spurious
  mid-window "resets" that double-counted weekly-% consumption, pulling the dollar value well below its
  true level. Calibrating over recent windows also lets the number track Anthropic's shifting weekly
  mechanics instead of blending old and new regimes.

### Added

- A `ccusage_cost` history column plus a `PRAGMA user_version` schema migration (existing DBs upgrade in
  place, additively — no data rewrite): each sample now records the aligned cumulative ccusage `$`, so a
  future recalibration can use exact Δcost/Δwk%. Captured now, not yet read.
- `CCPOOL_CALIB_WINDOWS` — how many recent weekly windows to calibrate the `$/1%` over (default 3).

### Fixed

- Ingest now drops or clamps an out-of-range weekly `used_percentage`. Claude Code can leak the reset
  epoch into that field (a known upstream bug), which would otherwise poison the calibration history.
- The statusline no longer shows a stale weekly percentage after its reset time has passed — it
  suppresses the segment until the payload refreshes, matching the report path.

## [0.1.2] - 2026-07-13

### Fixed

- macOS binaries were killed on launch (`killed`, exit 137, no output) on stock Apple Silicon Macs.
  The v0.1.1 release signed them with quill (GoReleaser's cross-platform notarizer), whose Developer
  ID signature AMFI rejects fatally at exec on some macOS builds (`Broken signature with Team ID
  fatal`), so the process was SIGKILLed before `main()`. Signing now runs on a macOS runner with
  Apple's own `codesign` + `notarytool` (`scripts/macos-sign.sh`), which produces a signature macOS
  accepts everywhere. If you hit this on 0.1.1, `brew upgrade` to 0.1.2; to unblock an existing
  install without upgrading: `codesign --force --sign - "$(readlink "$(command -v ccpool)")"`.

## [0.1.1] - 2026-07-13

### Fixed

- Bare `ccpool` (no arguments) panicked with a slice-bounds error instead of defaulting to `status`:
  `dispatch` evaluated `args[1:]` before length-checking the argv. Fixed at the source; a CLI script
  test now covers the no-argument invocation (the entrypoint the golden suites, which call into each
  command directly, don't exercise).

## [0.1.0] - 2026-07-13

First public release: a single static Go binary that turns the account-global `rate_limits` % into
a dollar value for your weekly pool plus a pace verdict, and helps unattended sessions spend the
pool wisely. Complementary to `ccusage` and native `/status`, not a replacement.

### Added

- `ccpool status` — fuses the account-global `rate_limits` % with a ccusage-calibrated `$/1%` into a
  dollar value for your weekly pool plus a pace verdict.
- `ccpool check` — time, budget, and a keep-going/stop verdict for long or autonomous loops, with a
  working-hours runway (time-to-exhaustion measured per active hour).
- `ccpool run -- <cmd>` — downshifts subagent model/effort (`CLAUDE_CODE_SUBAGENT_MODEL` /
  `CLAUDE_CODE_EFFORT_LEVEL`) when you're burning ahead of pace, so unattended loops conserve the pool.
- `ccpool review [days]` — retrospective that flags expensive-model turns spent on trivial work.
- `ccpool warn` — Claude Code hook (`UserPromptSubmit` / `PostToolUse`) warning the agent mid-turn when
  over pace, near the 5h cap, or near context auto-compaction.
- `ccpool rhythm` — reads recent transcripts to gauge day/night rhythm strength and suggest
  `CCPOOL_WAKE_HOURS` / `CCPOOL_WORK_DAYS`; a suggester, never an auto-applier.
- `ccpool statusline` (+ `--embed`) — renders the pool gauge for a statusline, composable inside a host
  statusline as a ccstatusline widget.
- `ccpool init` — one-command onboarding that wires the statusline + `warn` hooks into
  `~/.claude/settings.json` and installs the bundled `checking-usage` skill into `~/.claude/skills/`:
  dry-run diff by default, `--apply` merges after a timestamped backup; idempotent, never-clobber,
  symlink-aware.
- Fails open across the hot path (hooks + statusline never break Claude Code) and delegates every
  dollar to `ccusage`, degrading to `%`-only when it's absent.

[kac]: https://keepachangelog.com/en/1.1.0/
[semver]: https://semver.org/spec/v2.0.0.html
