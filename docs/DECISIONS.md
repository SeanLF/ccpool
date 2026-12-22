# ccpool — exploration, research & decisions (2026-07-09)

A dense one-day session. This records what we tried, what we rejected **and why**, the
research, the competitor/market analysis, and the decisions — so none of it is lost to
context compaction or the scratch wipe. (Governor-era detail also in
`~/Developer/_dotfiles/scratch/ccgovern-poc/FINDINGS.md`, which is gitignored/ephemeral.)

## TL;DR — where we landed

- Started at "extract dotfiles usage tooling into shareable mini-repos"; explored a **Claude
  Code budget *governor*** as the product; **banked the governor product** after ~40 rounds
  of deflation; **built `ccpool`** instead — a personal free tool for "get the most out of a
  fixed Claude subscription pool."
- Four differentiators no incumbent has: **pool $-value** (fuse rate_limits % × ccusage cost),
  **pace-aware fan-out downshift** (env vars — the only working lever), **provisioning review**,
  and a **rich coloured statusline**. DECISION: consolidate Sean's dotfiles usage tooling INTO
  ccpool (use it; not ship it outward).

## The journey

1. **Idea:** package dotfiles usage tooling for sharing.
2. **Governor product** explored: cap Claude Code fan-out spend against the weekly pool.
3. **Deflation cascade** (each verified, each killed — see graveyard).
4. **Fable's reframe:** *degrade, don't block* — steer model/effort by pace instead of gating.
   Best idea of the session; its proposed mechanism (hook `updatedInput` rewriting model) was
   empirically **false**, but the env-var lever works.
5. **Pivot:** on a subscription, cap on the account-global `rate_limits` % (Anthropic already
   aggregates it across the fan-out) — no ledger/estimate needed; `$` becomes a *readout*.
6. **Built ccpool** and started consolidating the existing tooling into it.

## The graveyard — tried & rejected, with reasons

- **"No one's in this space"** → FALSE. ccum (Claude-Code-Usage-Monitor, ~8.4k★, meter, no
  enforcement) + claude-ration (npm governor).
- **Meter (surface weekly %)** → redundant on arrival vs ccum.
- **Reset-correctness** ("model the real reset cadence") → the ~72h "reset" people observed was
  a **June-2026 accounting BUG** (Anthropic fixed + mass-reset Jun 19; @ClaudeDevs). Intended
  design is a **rolling 7-day window from first prompt** (Claude Code issue #51222, closed
  not-planned). Mechanics **churn ~monthly**. Lesson: *trust the number reported now; never
  model/reverse-engineer the cadence.*
- **Launch-timed pool bumps** → first killed as n=1/mundane, then evidence showed announced
  **mass resets** (May 15, Jun 19, Jul 9) clustered around competitor launches (Jul 9 = GPT-5.6)
  — the pattern is REAL but **unbuildable** (rare, discretionary, self-erasing if publicized).
- **$-reservation ledger across fan-out** (the "novel wedge") → a correct **OCS / credit-control
  primitive** (RFC 8506), PROVEN under real OS-level concurrency + a real `say-hi` fan-out (naive
  overshoots 162%; two-phase reservation bounds it, never kills in-flight). **But killed for the
  subscription audience:** (a) **no real-time $** — `cost.total_cost_usd` is 0 on ~13/19 sessions
  (Max isn't per-token-billed), so "cap actual $" governs a phantom; (b) TTL auto-refund frees
  *still-running* long turns → cap defeated; (c) multi-turn reserve overwrites accumulated actual;
  (d) incremental PostToolUse gating is blind to no-tool token burn (the exact flaw gen-1 died
  for); (e) estimate fat-tail (per-step cost max = 16× median). LiteLLM already ships this
  primitive (buggy leak, #27639); it's **API-user turf**. And the **multi-card problem**: the
  pool is drawn by app + cloud + other machines a *local* ledger can't see — so % (which Anthropic
  aggregates) is the right signal, not a local $ ledger.
- **Dynamic hook downshift** (rewrite subagent model via `updatedInput`) → empirically FALSE:
  the Agent/Task tool_input is `{description, prompt, subagent_type, run_in_background}` — **no
  `model` field**; hooks docs confirm only `SessionStart` *receives* a model field and no hook
  can *set* model/effort. The working lever is the **`CLAUDE_CODE_SUBAGENT_MODEL` /
  `CLAUDE_CODE_EFFORT_LEVEL` env vars** (VERIFIED: a subagent actually ran haiku).
- **Detect the work rhythm from usage (auto-profile)** → PoC'd against 407k real transcript
  events (2026-07-10), then banked. Findings: circular resultant length **R = 0.22–0.33**
  (all-time / last-30d) — Sean is near-**even/24-7** because the overnight loops smear the
  circadian signal, so `even` is empirically the right default. The killer insight: **detection
  is self-obviating** — pace-value and detectability both scale with R, so you only *need* a
  schedule profile when the rhythm is strong (high R = easy to read), and when it's weak (low R,
  Sean) `even` is already correct. No "valuable-and-hard" middle → no BOCPD/ADWIN change-point
  machinery. Timezone travel (UTC-stamped jsonl) further poisons naive hour-of-day detection,
  but that's a red herring given the above. **Shipped** as the opt-in `ccpool rhythm`
  *diagnostic* (`rhythm.rb`): compute R on a recency window, R-gate the output (high → suggest
  concrete `WAKE_HOURS`/`WORK_DAYS`; low → stick with `even`), SUGGEST only, never auto-apply.

- **Built-in status.claude.com outage warning** (poll Anthropic's Statuspage, warn in the
  statusline + `status`, opt-in at `init`) → designed 2026-07-16, **not built.** status.claude.com is
  an Atlassian Statuspage (`/api/v2/summary.json`; `status.indicator ∈ none/minor/major/critical` +
  active-incident name). Confirmed the whole space *polls* it (Pulsetic, IsDown, StatusGator,
  Helicone, AIWatch) on a ~5-min cache; a **webhook is a non-starter** for a local CLI, which has no
  public endpoint to receive the POST. But **[AIWatch](https://ai-watch.dev) already ships exactly
  this as a drop-in**: a CORS, no-auth, 5-min-cached `/api/status/cached` built to pair with a
  ccstatusline **Custom Command** widget, the same slot ccpool occupies. Building a copy inside ccpool
  would (a) break the **zero-network, local-only** posture for everyone (not just opt-ins), (b)
  duplicate a maintained service, (c) risk **crying wolf on a stale cache** on the fail-open hot path
  (a resolved incident shown as live). **Decision: document AIWatch as a sibling widget (README), stay
  network-free.** Reconsider only if AIWatch dies, or if a *first-party* tie-in to the pool verdict
  ("your throttle is the service, not your pool") ever justifies ccpool's first network call.

## Research findings (durable)

- **Weekly limit** = rolling 7-day from first prompt; Anthropic keeps it opaque (deliberate).
- **Hooks & model/effort:** no hook can set model/effort/budget; `updatedInput` is tool-args-only;
  `$CLAUDE_EFFORT` is readable not settable. Subagents default to inherit parent model + high
  effort. Env vars are the only steering lever (and launch-time only).
- **Detection:** per-turn model = `message.model` in `~/.claude/projects/**/*.jsonl` (subagents in
  `<session>/subagents/agent-*.jsonl`; skip `<synthetic>`); **effort is NOT logged per turn** —
  proxy from output-token volume + tool-call count (normalize per model; `ultrathink` inflates
  invisibly). Background Haiku (summaries, titles, `/usage`) is out-of-band ~$0.04/session, absent
  from transcripts. No native per-task model router (`opusplan` is the only one).
- **ccusage:** its `blocks --json`/`daily --breakdown` field surface is the *most stable part* of
  the tool (survived 20 "epoch-semver" majors + a Rust rewrite). Risk is `@latest` inheriting a
  Node-version bump (v19 → Node ≥22.11) or rewrite regression → **pin `@20`**; guard fields as
  optional; `models` can be prefixed (`"[pi] gpt-5.4"`). Never hand-roll pricing.
- **$/1% calibration:** ~$26–33 of ccusage API-equivalent per 1% of the Max-20x weekly pool
  (pool ≈ $2.6–3k/wk); supersedes an older manual ~$45 estimate.
- **Prior art / correctness:** our design = OCS/credit-control (RFC 8506), NOT a rate-limiter
  (those refill; a weekly cap must stay capped). Real-world failure mode is reservation **leak**
  (LiteLLM #27639), needs lease-renewal + fencing tokens (Kleppmann) — but that's over-engineering
  for a best-effort personal guardrail.

## Competitor & market analysis

- **ccum** (8.4k★): mature meter, no enforcement, 3-tier confidence hierarchy, has $ AND % but
  never fuses them into "$ of pool left". Steal: staleness/leak-bug (#52326) robustness.
- **claude-ration** (npm v0.1.x): the only governor — but **fails open unattended** (fetches
  OAuth only in the statusline, hooks read stale cache), single global counter, no $, no per-hour.
  Steal: one-command install + MCP self-service.
- **ccusage**: cost only; can't see `rate_limits`. We delegate to it.
- **LiteLLM**: ships reserve/reconcile budget (buggy); API/team turf.
- **Anthropic direction** (their billing + docs): managed *cloud* agents (extra billing), soft
  `task_budget`/effort guidance (calls `max_tokens` a "blunt instrument"), discretionary pool
  resets. Points AWAY from a hard client-side governor — but they will NOT build weekly-pacing
  for flat-fee *local* users (misaligned incentive), so that gap is ours/the ecosystem's.
- **Native `/status` Usage + Stats tabs** (shipped ~2026-07; the biggest competitive event so
  far). Usage tab now shows weekly % (all-models AND a separate Fable bucket), 5h %, per-model $,
  AND diagnostic tips — *"81% subagent-heavy → configure a cheaper model", ">150k context",
  "8h+ loops", "4+ parallel share one limit"*. That **ate the meter + `review`'s diagnosis**
  (its first-of-kind claim). Stats tab shows a day×hour activity heatmap (the very rhythm data
  "detect-from-usage" wanted — but display-only, wired into nothing). **What survives, and it's
  exactly Sean's persona:** ccpool *projects* (working-hours runway, throttle-before-reset),
  *enforces* (`run` auto-downshift — native only *advises*), *decides* (`check` verdict for
  loops), and *delivers proactively* (mid-turn `warn`, always-on statusline — native `/status`
  is a manual pull an autonomous loop can't open). Net: as a *product* native torched most of
  the surface; as a *personal tool that drives your own loops within the pool* (the DECISIONS
  call: "use it, not ship it"), the enforce+project+decide core is still uniquely ccpool's.
  - **CORRECTION (2026-07-10 due-diligence):** the "ate `review`'s diagnosis" claim above was
    **overstated**. A fresh pass over the current Claude Code docs/changelog (`/usage`, `/stats`,
    analytics) finds native has **no** expensive-model-on-trivial-work signal (no "Opus did
    trivial work → downshift"; the diagnostic *tips* are about subagent-share / context / loop
    length, a different question than `review`'s per-turn provisioning check), and the Stats
    activity view is a **day-of-week grid, not the day×hour heatmap** claimed — so it doesn't even
    overlap `rhythm`'s hour-of-day analysis. Net: native absorbed **visibility** (richer
    dashboards) but not the **diagnosis/decision** layer. `review` and `rhythm` are **less
    subsumed than feared** — which *strengthens* the lean-KEEP, it doesn't just permit it.
    (Source: `claude-code-guide` research pass; treat as directional, re-verify against `/status`
    before any cut.)
- **Market (IICP/persona):** beachhead = the autonomous-agent operator (Sean; known best,
  positive product-strength). But conversion play is NOT out-metering ccum (sticky) — it's owning
  the unserved "get the most out of your fixed pool" category. As a *free tool* the bar is lower;
  the maintenance-treadmill fear is also lower than assumed (ccusage field surface stable + pinned;
  we read Anthropic's live number instead of modeling it).

## Design decisions

- **Governance signal = account-global `rate_limits` %** (not a local $ ledger — multi-card).
  `$` = readout (API-equivalent, self-calibrated, drifts w/ promo/tier).
- **Downshift = env vars at launch** (`ccpool run`), not hooks (can't) — coarse but right grain
  for an unattended fan-out; respects a user-set model; coasts near reset; 5h-hot triggers it too.
- **Freshness = 2min** (statusline re-renders multi-x/min when active; past it → estimate tier).
  **3-tier:** fresh / estimated-via-accrued-cost / stale-with-warning. Fail OPEN everywhere.
- **Pruning opt-in** (deleting files is never silent-by-default); `ccpool prune` + status nudge.
- **Statusline bar uses 24-bit truecolour** (16-colour cyan got remapped to pink by Ghostty). *(Superseded 2026-09-24: the bar is dim by default; see the last section.)*
- **ccusage pinned @20**, fail-loud schema-probe.

## Methodology (the real dividend)

Verification-as-the-work. ~40 rounds; **every exciting premise deflated under checking** — 3
adversarial "hater" passes + a Fable cold-start review + empirical spawn-and-look tests. The
optimism was always steepest where the evidence was thinnest (Fable "verified" a model-rewrite
mechanism that a 5-second test disproved). The value was the well-defended NO and a tightly
scoped build, not a big misdirected product.

## Current state & roadmap

**Update 2026-07-10** — the consolidation is DONE and LIVE. Every roadmap TODO shipped, each
review+adversarially-reviewed, ~85 hermetic tests. New modules: `warn.rb` (`ccpool warn`, now
wired at Sean's UserPromptSubmit/PostToolUse hooks), `check.rb` (`ccpool check`, the checking-usage
skill now points here via a symlink to ccpool's canonical `skills/checking-usage/SKILL.md`),
`profile.rb` (schedule-aware pace), `runway.rb` (working-hours-to-reset). Also: statusline parity
(anomaly log + per-session/ses-keyed history dedup, which surfaced + fixed a latent $/1%
calibration inflation); history write-throttle + opt-in `prune --history`; `CCPOOL_DOWNSHIFT`
enforce/advise/off toggle; context-compaction warn now keys off ABSOLUTE token headroom (a 1M
window isn't nagged at 85%). Old files retired (usage-pace-warn.rb, checking-usage/usage.rb+burn.rb,
statusline-command.rb) across ~/.claude + dotfiles.

Key design threads this session (see graveyard/competitor above): pace reorganized around two
orthogonal knobs (`WORK_DAYS × WAKE_HOURS`, 24/7 default) with named profiles as sugar; the
working-hours runway (SRE error-budget burn-rate shape) as the actionable reframe of "% left";
detect-from-usage PoC'd, banked, then shipped as the opt-in `ccpool rhythm` diagnostic. Possible
later: Rust reimpl if the warn hook's ~67ms Ruby startup ever bites a tight loop.

**Update 2026-07-10 (part 2) — the sharing pass.** Reframe: ccpool is meant to be *shared*, so
onboarding earns its keep. Shipped + decided:

- **`ccpool init` (BUILT).** The onboarding vehicle: dry-run diff by default, `--apply` merges the
  `statusLine` + `warn` hooks into `~/.claude/settings.json` after a timestamped backup.
  Idempotent, never-clobber, symlink-aware (edits the real dotfiles target, keeps the link),
  aborts loudly on a dangling symlink or unparseable settings rather than corrupting them. Zero
  required config — the happy path is `ccpool init --apply` and nothing else. (`init.rb`, tests in
  `test_ccpool.rb`.) A review + silent-failure pass caught a dangling-symlink clobber, now fixed +
  tested.
- **Rust/Go reimpl (SCOPED, not built).** Measured the hot path: `warn`
  ~45 ms / `statusline` ~63 ms cold-process, of which **~32 ms is bare Ruby-interpreter startup**
  paid on every fire even when `warn` stays silent. Real usage = 6.1 tool-calls/turn → ~7 `warn`
  fires/turn → ~0.3 s/turn, **<1% of turn wall-clock**. Verdict: latency alone doesn't clear the
  bar; the real driver is **distribution** (one static binary, no Ruby dep) for the sharing goal —
  **defer the build**, recommend **Go** when it happens, port only the hot path first.
- **`--json` (DEFERRED).** No consumer parses ccpool today. Revisit when something actually does
  (e.g. an autonomous loop consuming `ccpool check` structured output instead of scraping text).
  Building it now is speculative surface. See `docs/CONFIG-AUDIT.md` for the env-var sweep.
- **Config audit (`docs/CONFIG-AUDIT.md`).** ~45 `CCPOOL_*`/`USAGE_*` vars inventoried against the
  "delight via sensible defaults, not config-everything" principle. Finding: a fresh user needs
  **ZERO** of them; ~15 are documented user choices that earn their keep; the ~30 undocumented
  ones are cheap `|| default` threshold escape-hatches, invisible on the happy path. The sprawl is
  low-cost and doesn't burden onboarding — keep defaults, don't grow the documented surface.
  **Followed through (owner sign-off):** demoted the 10 purest never-user-tuned internals
  (`USAGE_BURN_*`, `USAGE_SES_*`, `USAGE_CACHE_*_SECS`, `CCPOOL_BLOCKS_TTL`) to plain constants;
  kept the contestable-judgment knobs (`CHECK_*`/`WARN_*`/`RUNWAY_*`) as overrides.

**Update 2026-07-10 (part 3) — the composition pass.** `init` surfaced the real question: a shared
user who already runs a statusline (starship/powerline/ccstatusline) shouldn't have to abandon it
to adopt ccpool. Decided it's a **must-have for release** and built it, adversarially PoC-gated.

- **Positioning: ccpool is a specialized *pool gauge*, not a general statusline.** A cross-tool
  survey (8+ tools) confirmed everything a ccpool-only user would *miss* — model name, git, dir,
  cost/token breakdowns, themes, powerline — is **DELEGATE** (a host already does it well); and
  ccpool's **$-value-of-remaining-pool + pace is unique** (no surveyed tool renders it). So the gap
  closes by **composing**, not by growing features. Don't try to be a general statusline.
- **The stdin principle (learned the hard way).** Claude Code allows ONE `statusLine` command, and
  stdin is single-consumer, so two payload-hungry statuslines can't both read it. First-pass
  verification against ccstatusline's **README** said its custom-command widgets get only
  `terminal_width` → wrong conclusion ("must build a wrap-and-tee"). Verifying against **source +
  an empirical end-to-end capture (v2.2.22)** proved the opposite: ccstatusline forwards the
  **full payload incl. `rate_limits`** to widgets. **Lesson: verify against source/empirics, not
  docs — the README under-documented the contract and nearly cost a wrapper we didn't need.**
- **BUILT: `ccpool statusline --embed`** *(Superseded 2026-09-24: now `pool 45% +2↑`, no $; see the last section.)* — a compact `pool 45% $1.4k +2↑` segment (weekly % ·
  $-of-pool · pace), for embedding as a ccstatusline custom-command widget. `init` detects a
  ccstatusline host and prints the widget recipe instead of clobbering it (won't replace even with
  `--replace-statusline` — composing is strictly better). ccpool stays downstream + tiny; the host
  owns layout/model/git.
- **The widget-$ fix.** The $ moat was only computed by on-demand commands, so a widget-only user
  would see it blank. The statusline path now fires a **throttled, detached, fail-open calibration
  warm-up** so the $ self-populates however ccpool is invoked. Two silent-failure gaps found in
  review + fixed: the detached child's ccusage schema-drift signal now hits the persistent log (was
  `/dev/null`); a corrupt calib cache self-heals (Hash-guard) instead of crashing the warm-up.
- **Adversarial scorecard (cut under PoC — the methodology holding):** *rhythm-weighted projection*
  — CUT (real R=0.327, weak → identical to linear; already handled by `Profile`). *Daemon
  fast-render* — DEFER (render is spawn-free, ~47 ms, <1% of turn; and it'd re-solve what the
  deferred Go port does). *Dated exhaustion landmark, API-health indicator* — DEFER (polish /
  network-fetch nice-to-haves). *Wrap-and-tee (ccpool wraps a host)* — demoted to a fallback only
  for non-forwarding hosts (powerline `&&`-chaining, CCometixLine), since ccstatusline (dominant)
  forwards the payload and B works today.
- **Upstream contribution (open):** ccstatusline's README materially under-documents that custom
  commands receive the full payload — a trivial docs PR would help every widget author. Not done.

## Roadmap → v1 (2026-07-10)

The Ruby tool is feature-complete for its lane (init, composition, downshift, verdict, warn,
statusline, review, rhythm) and well-tested (~160 hermetic cases). **Decision: freeze Ruby scope —
no new features pre-migration** (each is paid for twice) — and stay in lane (everything outside
"get the most out of a fixed pool" the competitor survey put in DELEGATE). **v1 ships in Go.** The
migration is its own focused effort, executed from a clean session per the playbook:

- `docs/standards/go.md` — Go idioms + the GoReleaser/Homebrew release path.

Immediate next actions before the port: add a git remote + push (activates CI + the issue/PR
templates, which are dormant with no remote), and grab a real in-Claude-Code statusline screenshot
for the README. Post-v1: revisit deferred items (per-model weekly buckets if the payload carries
them, `--json` if a consumer appears) from the stable Go base.

## Go migration — execution decisions (2026-07-10)

Locked at the top of the migration session.

- **Module `github.com/SeanLF/ccpool`; tap `SeanLF/homebrew-tap`; targets darwin+linux × arm64+amd64.**
  Go 1.26.5, zero shipped deps; dev tools (gofumpt/staticcheck/govulncheck) pinned via go.mod `tool`
  directives. v1 ships ALL commands in Go and retires Ruby (the distribution win).
- **Homebrew via GoReleaser v2 `homebrew_casks`, NOT `brews`.** `brews` (formula) is deprecated in v2;
  casks are the current path for a binary. Unsigned binary -> a `postflight` strips the Gatekeeper
  quarantine xattr, and `skip_upload: "auto"` keeps prerelease (rc) tags out of the stable tap.
- **Conformance is by EXECUTION, not by the Ruby test assertions.** The Ruby tests check substrings,
  so they don't pin exact bytes. Instead a Ruby "oracle" renders each fixture through the real
  statusline/seed_history/calibration and the Go test diffs against it: byte-identical for the
  rendered line (ANSI included) and the history rows; equal-to-4-decimals for the $/1% math. ccusage
  is mocked deterministically via `CCPOOL_CCUSAGE_CMD` (a fake script) so compute is testable without
  npx. Ruby is wired into the Go CI job so the diff runs in CI too.
- **Ruby's int-vs-float JSON distinction is preserved via `json.Number`.** `JSON.parse` keeps `45`
  Integer vs `45.0` Float, which changes `fmt_dur`/history-row output; Go's default decode flattens
  both to float64. Decoding with `json.Number` keeps the original literal. Ruby's `String#to_i/#to_f`
  and `Float#round` semantics are reimplemented in `internal/rb` (unit-tested against Ruby values).
- **Snapshot files: semantic-identical, byte-identical for realistic payloads — NOT guaranteed
  byte-identical for exotic JSON literals.** Ruby writes `JSON.generate(parsed.merge("captured_at"))`,
  which re-tokenizes numbers (`1e5` -> `100000.0`) and re-escapes strings. Go can't reproduce that
  canonicalization without an ordered re-serializer (maps don't preserve key order), so instead we
  `json.Compact` the raw payload and splice `captured_at` last — byte-identical when the payload uses
  canonical tokens (every real Claude payload does; verified end-to-end against Ruby), differing only
  on inputs that never occur. The snapshot is machine-read (never displayed), so semantic equality is
  the true interop contract; this is a deliberate, bounded deviation from "byte-identical every file."

## Post-v1 architecture — measured options (2026-07-10)

With the Go migration complete, revisited "what makes this a *solid Go binary*, not just a faithful
port." Two framing corrections drove the analysis (owner): **(a) byte-identity to Ruby was a
migration constraint, not a product one** — now that Ruby is deleted, goldens are Go-defined and we
can re-baseline freely; **(b) binary size and zero-dep are NOT sacred** — 1 MB vs 5 MB is noise to a
`brew`/curl install, and runtime deps are acceptable. So decisions collapse to engineering merit:
does a change fix a real problem, or is it polish? Two spikes measured the load-bearing unknowns
(isolated throwaway modules; Go 1.26.5, M4 Pro; `CGO_ENABLED=0 -trimpath -s -w`).

**Binary-size spike (delta vs 1.64 MB baseline):** termenv +0.41 MB (6 mods), lipgloss +1.30 (16),
cobra +0.90 (7), cobra+fang +2.43 (**41 mods** — fang's supply-chain surface is the real cost, not
bytes), kong +1.93 (4), urfave/cli/v3 +1.59 (5), **modernc.org/sqlite +4.72 (25)**. All build
static/no-cgo and cross-compile to linux/arm64; modernc/sqlite confirmed genuinely pure-Go.

**SQLite hot-path latency spike (cold fork+exec, n=50):** sqlite (WAL, busy_timeout) **6.6 ms
median** vs json-files+flock **3.3 ms** vs bare-exec baseline 2.5 ms — i.e. ~+3.3 ms real DB work
per invocation. Both storage models pass an 8-way concurrent-process integrity test cleanly (WAL
absorbs contention; flock+tmp-rename has no torn appends). So SQLite does **not** fix a concurrency
bug we hit today; the current file+flock approach is correct.

**Verdicts (size no longer a counter-argument):**

- **Terminal rendering → `lipgloss` + `termenv`: DO.** Fixes a *real latent bug*: the statusline
  hardcodes 24-bit truecolor with no downgrade and gates only on `NO_COLOR`+`TERM=dumb`, so it
  renders wrong on 256/16-colour terminals and misses `COLORTERM`/CI detection. termenv is the
  colour-profile floor; lipgloss for styled layout. Highest leverage-per-risk. Re-baseline the
  statusline goldens to lipgloss output.
- **Storage → embedded SQLite (`modernc.org/sqlite`, pure-Go): DO, deliberately.** Verdict *flipped*
  once size stopped counting. It doesn't fix a live bug, but it *dissolves a whole category of
  bespoke, subtle code*: the 64 KB-tail dedup on concurrent history append, the glob-and-parse-every-
  snapshot reconcile (O(sessions) file reads ~7x/turn), the write-then-truncate prune, and — the
  big one — the interleaved-multi-session-log reconstruction (`Burn.envelope`) that exists *only*
  because history is an append log; in SQL it's a query. Cost is +3.3 ms/invocation (imperceptible)
  and a rewrite of a working subsystem — but the golden suite pins the *output*, so the storage swap
  is verifiable against the current behaviour. Needs a one-time importer for the accumulated history
  (snapshots/caches can start empty; they self-refresh). Use `sqlc` for typed SQL, not an ORM. This
  is the biggest v2 rock.
- **CLI → `cobra`: DO; `fang`: optional/defer.** cobra (+0.90 MB, 7 mods) buys shell completions,
  consistent `--help`, man pages — real adoption UX for a tool meant to be shared, for a small dep
  surface. fang (charm-pretty help) costs 41 transitive modules for cosmetics — skip until wanted.
  (kong is the minimal-surface alternative at 4 mods if we don't want cobra's tree.)
- **Testing → `pgregory.net/rapid` (property tests on pace/burn/runway invariants) + stdlib fuzzing
  (JSON/transcript/number parsers — the real threat model) + `testscript` (CLI e2e): DO.** Test-only,
  zero binary cost; the durable strategy vs fixture-matching. Keep goldens as regression.
- **`log/slog` for diagnostics; drop the `rb.To[IF]` shims for *config* parsing (clean strconv +
  validation), keeping `internal/rb` only for the on-disk `json.Number` data contract: DO.** Free
  cleanups.
- **ccusage: KEEP (do NOT reimplement cost natively).** Owning a churning pricing table is the
  danger the "delegate every dollar" invariant exists to avoid (owner call, 2026-07-10). Reconfirmed.
- **Not worth it:** a config framework (fights the zero-config-defaults product invariant), an ORM
  over SQLite, `x/text` for comma-grouping.

**Sequencing:** (1) lipgloss/termenv + slog + rb-shim cleanup + the Go-native test stack — low-risk,
land first, re-baseline goldens. (2) cobra. (3) the SQLite storage rework behind a one-time history
importer, verified against the golden suite. None of this is required for a shippable v1 — the
current Go binary is complete — it's the "built like it belongs in Go" pass.

## Post-v1 spike results + scope update (2026-07-10, later same day)

The "Post-v1 architecture" options above were then de-risked with spikes and the scope was clarified.
Full plan: `docs/ROADMAP.md`.

- **Scope:** single user today, but **releasing to outside users is the goal after the v2 pass** — so
  it's release-prep. No legacy user base to migrate (reformat the store freely now); adoption UX (cobra)
  and a robust store (SQLite) are on the release path, not optional.
- **A1 lipgloss/termenv — VIABLE (spiked).** Forcing `termenv.TrueColor` emits colour on Claude Code's
  non-tty pipe (beats termenv's auto-strip); 256/16 degradation is a one-constant swap; no panic on
  degenerate input. Required gate: forcing bypasses NO_COLOR, so branch on `out.EnvNoColor()`. Honest
  value: a non-tty hook can't auto-detect the target terminal, so A1 buys cleaner rendering + proper
  NO_COLOR + *opt-in* degradation (via `CCPOOL_COLOR`/`COLORTERM`), not an automatic 16-colour fix.
- **Fail-open — VERIFIED (fuzz).** 7 stdlib fuzz targets over the parsers (`rb`, statusline render,
  calib blocks, history seed), ~60M execs, zero panics. Committed (`internal/*/*_fuzz_test.go`).
- **SQLite storage — envelope→SQL CONFIRMED, with a load-bearing condition (spiked on real 56k-row
  history).** `Burn.envelope` reduces to `max(wk) OVER (ORDER BY t, rowid ROWS BETWEEN UNBOUNDED
  PRECEDING AND CURRENT ROW)` — the DEFAULT `RANGE` frame lumps tied timestamps and diverges, and the
  real history is 76% tied timestamps. Requires arrival-order inserts for the `rowid` tie-break. The
  history importer is a **one-off script (not Go/product code)** — outside users install fresh.
- **ccusage clarified:** `ccusage@20` via npm IS the Rust binary (npm `latest` == 20.0.17); its schema
  is `blocks`/`startTime`/`isGap` and our parser matches. No multi-schema adapter needed. The
  ccusage.com docs' `data`/`blockStart` schema is a newer/other surface we don't hit. Node-runtime
  lever if wanted: `cargo install ccusage` (same schema) + `CCPOOL_CCUSAGE_CMD`.
- **Live data-hygiene fix applied:** purged a synthetic `session="bench"` / `wk_reset=9999999999`
  sentinel row from `rate-limit-history.jsonl` that was collapsing the weekly burn envelope to one
  sample.

## Sprint A shipped + config file + architecture validation (2026-07-10, later still)

All of Sprint A landed (A0 `resets_at`-jitter fix, A1 termenv colour, A2 env-config off the `rb`
shims, A3 slog anomaly trail, A4 rapid property tests + testscript e2e, A5 blocksArray fail-loud).
Then a config-file feature emerged from a conversation about how users actually configure ccpool.

- **Config FILE shipped (not a config framework).** `~/.ccpool/ccpool.json`, resolved **env > file >
  default**. This refines, not contradicts, the "no config framework" decision: no multi-source
  precedence matrix, no schema-validation engine, no live reload; just a persistence layer so a
  user's chosen/detected values survive without exported env vars. A2 made it cheap — every numeric
  knob already routed through `internal/env`, so the file layer is one change there. Scope = the
  bucket-2 user-shape choices (pace family, downshift, clock, colour, tier, history) + an `enabled`
  kill-switch; the CHECK_*/WARN_*/RUNWAY_* threshold hatches stay env-only. Detection (pace via
  `rhythm`, clock via the OS) seeds it ONCE off the hot path. Full design: `docs/config-file-design.md`.
  Seed rule learned the hard way: never seed `pace.profile=custom` (that routes `profile.Load` to the
  all-ones weight-vector path and silently disables the day/hour gating); seed `work_days`/`wake_hours`
  and leave the profile default, exactly as `rhythm.Suggestion` already tells humans.
- **Daemon/server statusline — REJECTED (measured).** Each hook is a fresh short-lived process
  (~3.5ms: ~1.84ms fork/exec floor + ~1.5ms Go runtime init), NOT long-running. A shell client
  (`sh -c :` = 3.92ms) is SLOWER than the whole Go binary, so "daemon responding to bash" is a
  non-starter. Only a minimal C thin-client (`nc -U`) + a resident daemon could save ~2.5ms/render,
  at the cost of a resident process, socket lifecycle, `nc -U` portability (only BSD nc present), and
  a fail-open fallback for when the daemon is down — ~0.5% of a core even at heavy multi-session use.
  Not worth it. Corollary: since every hook is a fresh process, in-process memoization is useless
  across renders; only DISK persistence caches cross-process (the config file, the calib/blocks caches).
- **$/1% recompute cadence — VALIDATED, no change.** The displayed `$` already updates every tick
  (`(100 - live_used%) × dpp`, used% read live from the payload); only the slowly-moving ratio `dpp`
  is cached (6h TTL, warmed by a DETACHED process — a goroutine can't outlive the render). Reset to 0
  (weekly or a surprise Anthropic reset) is handled: the display reads the live number; the
  calibration segments at hard wk drops + `wk_reset` windows with the same 300s jitter tolerance as A0.
- **cacheState kept (measured cheap).** *(Superseded 2026-09-24: retired for the native `prompt_cache` field, see the last section.)* The prompt-cache "going cold" countdown reads a bounded 32KB
  transcript tail ~0.3ms/render (the whole render is ~5ms, process-startup-bound). Not a hot-path cost.
- **clock=auto costs ~8ms** (a `defaults read` subprocess), but only on `status`/`check`/`rhythm`
  (on-demand), never the statusline. Persisting the detected `12`/`24` to the config eliminates it.
- **Hook payload has no plan/tier field** (verified against a live snapshot: it carries
  session_id/model/version/effort/thinking/fast_mode/cost/context_window/rate_limits{five_hour,
  seven_day}). So `tier` can't be auto-detected; it stays a plain user-set value.
- **Storage data model — three durability tiers (Sprint B).** The SQLite DB holds only regenerable
  data: DURABLE INPUTS from the CC payload (`history` time series, `snapshots`) that regrow if lost,
  and CACHES of ccusage-derived state (`kv`: calibration `$/1%`, `blocks`, the `warming` marker) that
  recompute. Neither is source-of-truth, which is why `store.Open` self-heals a corrupt DB by
  recreating it empty (Task 4) and why `ccpool.json` — the one irreplaceable user intent — stays a
  hand-editable FILE, never a DB row. Corollary ("store the inputs we get from CC, not ccusage"): we
  persist the CC payload's `cost.total_cost_usd` (Claude Code's own session cost, a stable input) but
  never a ccusage-derived `$` as durable data — that is a TTL'd cache. The write-only `tier` history
  column (env config, never read; see the plan/tier note above) was dropped for the same reason.
- **ccusage pinned `@20` not `@latest` — verified reason is SCHEMA, not pricing (2026-07-12).** ccusage
  `@20` (20.0.17) defaults to `--mode auto` (uses Claude Code's logged session-time `costUSD`, else
  recomputes) and `--offline=false` (fetches CURRENT pricing from the API). So pricing stays current
  regardless of the pinned version — floating to `@latest` buys no `$` accuracy and only risks a
  breaking change to the `blocks[]` shape ccpool parses. Pin for schema stability; the fail-loud shape
  probe (`compute.go` stderr warning: `$` disabled, not silently zeroed) backstops a surprise change.
  Graceful degradation confirmed: no ccusage / no network -> `npx` fails -> empty output -> `%` shown
  without `$`, never a crash.
- **Sprint B queued follow-ups (post-storage, non-blocking).** Recorded so they aren't lost with the
  session: (1) **Dissolve `internal/rb`** (the retired-Ruby compat shim; user-greenlit). `ParseObject`/
  `Num` are legit JSON-reading primitives, just misnamed -> rehome as a `jsonx`/`payload` helper;
  the rounding (`RoundToInt`/`Round1`/`Fmt1`) is a real display decision (half-away-from-zero for
  DERIVED numbers -- burn %/h, pace, $, day counts; CC gives integer % so rounding raw % is a no-op)
  -> move to `internal/fmtx`; `ToI`/`ToF` (Ruby lenient string coercion) -> `strconv` at the 4
  regex-clean sites (analyzer/rhythm/warn). This deletes the package and the Ruby association.
  (2) `status.historyCleanup` still stats the legacy JSONL for a size nudge -> repoint to DB size or
  retire. (3) `classify` folds persistent CANTOPEN/READONLY/FULL into `StateTransient`; a 4th
  `StateBlocked` (or threading the error) would let loud commands name an actionable path/permission
  fault -- deferred, since the 3-state model was deliberate. (4) Consider `--offline` as ccusage's
  default (network-independence) with online as an escape hatch, when kv lands (Task 13).
- **Unified store => snapshots and history share fate (Sprint B T12, 2026-07-12).** Once snapshot
  READS moved off files into the one DB, "history unreadable while snapshots readable" stopped being a
  reachable state: an unreadable store (`store.Open` non-OK) loses BOTH. The old `check` conformance
  staged that split by keeping snapshots as files while making the DB a directory; that split is gone,
  so the two cases (`corrupt-unreadable`, `history-unreadable`) collapsed into one honest
  `store-unreadable` (transient -> "retry") case, and the defensive `weeklyLines` burn-line branches
  (history read failed / unreadable, still reachable if a query fails on an otherwise-open store) moved
  to a unit test. `absentOrCorrupt` keys off the read state (StateOK+empty = warm-up); the design doc's
  "rows present but none parse -> corrupt" fold into warm-up because payloads are valid JSON by
  construction and `Open` self-heals real corruption to StateOK-empty. `pool.LoadSnapshots` kept its
  signature (opens its own store, fails open) so `report`/`warn`/`run` migrated with zero edits; the
  triple store-open in `status` (ResolveWeekly + burn + snapshots) is accepted for an on-demand command
  and left for a possible T13/T17 consolidation. Byte-identical was NOT chased here (user call).
- **Thread ONE store per command, not per-call opens (Sprint B T13, 2026-07-12).** The migration
  initially kept each reader self-contained (every function `store.Open`s its own handle) because that
  mirrored the retired file world, where each function independently read its own FILE -- cheap for
  files, wasteful for a DB (a `schema Exec` per open). Moving calibration into the DB the same
  self-contained way would have made the statusline RENDER open the DB ~4x (capture, warm's staleness
  probe, and `DPP` in both Render and RenderCompact). T13 instead threaded a single `*store.Store` from
  each command entry (`statusline.Command`, `status.Status`, `check.Report`, `run.DownshiftEnv`,
  `warn.Run`, `initcmd` preview, the detached `WarmCalib`) down through the leaves
  (`pool.LoadSnapshots(s)`, the whole `calib` API, `report.ResolveWeekly(s)`, the render/preview/capture/
  warm functions). A render now opens once. Every leaf is nil-safe (nil store -> fail open: no
  snapshots / cold cache / no $), so the hot path still degrades silently when `store.Open` fails. This
  is the shape a from-scratch Go+SQLite build would have; the earlier same-signature self-contained
  reads were migration-conservatism (small reviewable steps), retired once the file world was gone.
  A per-command `store.OpenForCommand()` helper was considered for the `s, _ := store.Open(); if s !=
  nil { defer s.Close() }` boilerplate but the explicit 3-liner reads clearer for a handful of sites.
- **Warming throttle stays a FILE; calibration + blocks are kv CACHE rows (T13).** The $/1%
  calibration (`{dpp,at}`) and the ccusage blocks cache (`{raw,at}`) moved into the `kv` table (the
  regenerable CACHE tier -- recomputed from ccusage/history, never source-of-truth). The warm-up
  throttle marker did NOT: it is a 5-minute "don't re-fork the recompute" LOCK, not durable state, and
  its natural check is a filesystem mtime that `kv` has no equivalent for (`updated_at` is bookkeeping
  only). It stays a file (`paths.WarmMarker` = `$Home/calib.warming`), the same shape as warn's `/tmp`
  throttle markers -- forcing it into `kv` would trade an mtime check for a store round-trip and a
  stored-epoch dance for no benefit. `paths.CalibCache`/`BlocksCache` and the
  `CCPOOL_CALIB_CACHE`/`CCPOOL_BLOCKS_CACHE` env overrides were deleted (the cache location is
  `CCPOOL_DB` now). The kv value blob shapes are unchanged, so nothing downstream re-parses differently.
- **Corrupt DB now heals-WITH-RESTORE, not to empty (reverses T4; 2026-07-12).** T4 shipped
  "corruption -> quarantine + recreate EMPTY (fresh install and post-corruption share the path)". A
  corruption PoC (5k-row DB, 5 corruption types) + prior-art research (`docs/db-recovery-design.md`)
  showed that was too aggressive AND had a real bug: the auto-wipe fires on header/truncation corruption
  and then `check` printed the **fresh-install message** — disguising a data-loss event as a new
  install. And history is NOT cheaply regenerable (weeks to rebuild calibration/burn), unlike the T4
  rationale assumed. So, following the Firefox `places.sqlite` pattern (quarantine + restore the
  valuable table from a rolling backup; let the cheap data regenerate): (1) a rolling last-known-good
  **`VACUUM INTO` backup** (`store.Backup`, gated ~daily from the detached warm process, self-validating
  since VACUUM INTO fails on a corrupt source); (2) **`Open` auto-restores history** from that `.bak`
  after quarantining, and drops a `<db>.recovered` breadcrumb; (3) `status`/`check` show a truthful
  show-once recovery notice naming the quarantine + a `sqlite3 .recover` recipe, never the fresh-install
  copy. **`ccpool doctor` was considered and DROPPED** — with auto-restore-from-daily-backup, a recovery
  command only salvages the sub-24h gap from the quarantine (marginal); the breadcrumb's recipe covers
  the rare manual case, so no ladder-carrying command is worth it. Fail-open is preserved: the hot path
  still recreates-and-renders; the change is that it no longer *silently* accepts empty when a backup
  exists. `modernc` can't call `.recover` (extension not ported) or the backup C API, so the backup is
  pure-SQL `VACUUM INTO` and restore is `ATTACH`+`INSERT..SELECT`. Kept `synchronous=NORMAL` (FULL is
  marginal for our write pattern; WAL+NORMAL already survives crash-mid-COMMIT).
- **No cobra (Sprint C reconsidered, 2026-07-12).** The roadmap's Sprint C proposed a cobra CLI for
  completions/`--help`/man-pages. Reviewed against the near-stdlib invariant and the tool's actual shape
  (hook-driven; ~8 human commands; a hand-crafted `usage()` cobra would replace with boilerplate): the
  one genuine gap was per-command `--help`, hand-rolled in ~a file (`helptext.go`, `commandHelp` map +
  `wantsHelp` that stops at `--` so `run -- foo --help` stays the child's). Completions/man-pages are low
  value for this shape. Invariant upheld; the roadmap's "adoption UX earns cobra" assumption didn't
  survive contact with the tool.
- **Critical latent bug found + fixed:** `internal/env` was never git-tracked on `main` — the user's
  global `~/.gitignore_global` `ENV/` (Python venv) matched `internal/env/` case-insensitively
  (macOS `core.ignorecase=true`), so `git add` silently skipped it since A2. A clean clone of main
  would have failed to build. Fixed with a repo-level `!internal/env/` negation; main-tip self-heals
  on merge (though the A2 commit `268e613` is individually un-buildable — a `git bisect` hazard on an
  unpushed repo, low-stakes).
- **Dependency-health signals: accept the transitive maintenance ones; keep termenv for now (2026-07-13).**
  still_active (SBOM-fed, informational-only in CI) flags 10 maintenance signals on the shipped binary —
  none are ccpool's code, none are CVEs (govulncheck is clean). They collapse to two transitive subtrees:
  `modernc.org/sqlite` (go-humanize, bigfft) and `muesli/termenv` (uniseg, go-colorful, go-osc52,
  go-isatty). termenv is used in ONE file for essentially one colour's tier-downgrade, so dropping it
  (hand-roll a tiny colour layer + precompute the teal bar's tiers) would kill 8/10 signals and honour
  the near-stdlib invariant — a clean, bounded, conformance-covered follow-up, but **not worth doing right
  now, so deferred.** The warning-severity staleness/libyear signals we can't act on are accepted in
  `.still_active.yml` (signal-scoped, so a real CVE on the same dep still fails; `expires: 2027-07-13` so
  the accept re-surfaces for review); the note-severity OpenSSF-Scorecard signals are left visible as
  informational. Bumped the still_active pin rc3 → rc4 for ecosystem-neutral SARIF (the Go findings were
  rendering with Ruby wording).
- **macOS signing: Apple codesign on a macOS runner, NOT quill (2026-07-13). Reverses the v0.1.1 bet.**
  v0.1.1 signed the darwin binaries with quill (GoReleaser's built-in `notarize.macos`, chosen so it
  could run on the Linux release runner). A friend on a stock Apple Silicon Mac (macOS 26.x) got
  `killed` (SIGKILL, exit 137) with zero output on every ccpool invocation. The system log was
  unambiguous: `AMFI: ... Broken signature with Team ID fatal` / `does not pass CT evaluation`;
  quill's Developer ID signature "does not satisfy its designated Requirement", and AMFI rejects it
  fatally at exec on some macOS builds (before `main()` runs, so no fail-open path can help; it's the
  kernel, not our code). It slipped through pre-release because it *ran on my Mac*, a macOS 27.0
  developer beta that happens to tolerate the malformed signature. **Lesson: a dev-beta Mac is not a
  valid test surface for signing; verify on a stock release Mac.** quill has documented signature
  defects of this shape (anchore/quill #16, #147). Fix: `release.yml` now runs on `macos-latest`
  (free + unlimited for public repos) and `scripts/macos-sign.sh` signs each darwin binary with
  Apple's own `codesign --options runtime --timestamp` + notarizes the cdhash via `xcrun notarytool`
  (a bare Mach-O still can't be stapled, same as before; the signature is what was broken). This
  supersedes the earlier "cross-platform quill so it runs on Linux" convenience and the stale
  "unsigned binary -> postflight quarantine-strip" note above: the binaries are properly
  Developer-ID-signed + notarized, so no cask quarantine hack is needed. Confirmed the diagnosis by
  ad-hoc re-signing the released binary (`codesign -f -s -`), which flipped it from "does not satisfy
  its designated Requirement" to "satisfies its Designated Requirement" and made it run on the
  friend's Mac; and by running the real script with the actual cert + notary key (`status: Accepted`,
  DR satisfied). To stop this class of bug recurring, `macos-sign.sh` ends with a **smoke-launch**: it
  execs the just-signed native binary on the (stock, non-beta) macOS runner, so a signature AMFI would
  reject fails the release right there instead of shipping. Validated on a stock runner via a
  `v0.1.2-rc.1` pre-release (ccpool-beta channel only) before cutting the stable v0.1.2.
- **$/1% is not identifiable to a point (~$13-30) on current data; the bottleneck is `wk%` capture
  quality, not the estimator (2026-07-20).** Re-investigated the calibration after the cached `$/1%` fell to $18.99 from
  the historically recorded $26-33; the working hypothesis (heavier Fable/Sonnet use lately) turned out
  wrong, and two of my own mid-investigation claims did not survive scrutiny. What holds, from a faithful
  replay against the live DB (57k rows, 07-02..07-20) reconciled exactly to the cached value:
  - **The algorithm replays correctly.** `wkRuns` reconstructs **9 runs**; `Sum(cost)/Sum(dw)` = **$18.99**,
    byte-matching the `calibration` kv row. The $26-33 era was simply a different, cache-heavier stretch.
  - **Model mix (Fable/Sonnet) REFUTED as the driver.** The runs are ~98-99% Opus by dollars yet span
    **$4.7-$33.9 / 1%**; mix that flat cannot move the number that far. At day grain (n=19 via ccusage's
    own per-day cost, no proration) `corr(Fable $-share, $/1%) = -0.02`, and Fable-heavy days had a
    *higher* median $/1% (26 vs 19), the opposite of the "Fable burns the weekly faster" worry. The
    support article (15424964) confirms Fable is a **50% sub-cap on the SHARED weekly**, not a separate
    bucket, so keeping Fable `$` in the calibration numerator (`allAnthropic` includes `claude-fable-5`)
    is correct, not a bug.
  - **RETRACTED: the "cache-read decoupling, r=0.998" smoking gun.** That correlation was an artifact
    twice over: `cost` is *priced from* cache-read tokens (`corr(cost, cacheRead)=0.98`, mechanical), and
    I had divided both sides by the same `dw` (a spurious ratio correlation, Pearson 1897). It carried no
    information beyond the pricing identity. Do not resurrect it.
  - **Numerator VALIDATED, denominator is the problem.** Block-proration cost reconciles to ccusage's own
    daily totals within +-5% (0.95-1.06), so the `$` side is sound. The `wk%` side is not: **51% of sampled
    minutes (1861/3628) carry conflicting `wk` readings**, mean spread ~10 points (max 50), 77% of them
    spanning >1 concurrent session (parallel Claude Code / subagent fleets each reading the account-global
    number at a different instant as it climbs), the rest one session's payload jumping within a minute.
    On top of that, fine-grained trajectories show stretches where `wk` climbs with **~$0 local cost**
    (e.g. 07-15 evening, +13 points at $0.1 each) = weekly % genuinely consumed **off this machine**
    (web / another device) that ccusage cannot see. Both inflate `dw` on the affected runs and deflate
    their `$/1%`. All 9 calibration runs come from one pathological high-churn window (07-08..07-15,
    resets + spikes); the cleaner recent data is too sparse to reconstruct runs.
  - **The number is not identifiable to a point on this data.** Every estimator/knob lands in **$13-30**
    with no principled way to choose within it: per-minute aggregation max(current)/median/min/last-write
    give $18.96/$17.22/$14.59/$13.55; a cost-backing floor ramps $19.75 (@$0.5) -> $28.78 (@$5) with no
    natural break; bootstrap pooled $18.9 [11.1,26.3] / median $24.4 [8.0,27.5]. Self-consistent *clean*
    runs (07-02, 07-15 split-half within ~1.2-1.7x) sit at the **$25-30** top of that range, which is
    likely the true purely-local rate; the pooled number is dragged below it by concurrency noise +
    off-machine leakage.
  - **Estimator (prior-art informed; no median swap).** The denominator carries the error (integer
    quantization, uniform +-0.5, var 1/12), which causes *regression dilution*. Ratio-of-sums `Sum y/Sum x`
    (current) is biased O(1/n), non-negligible at n~9; mean-of-ratios is worse (Jensen, biased up);
    **median-of-ratios fixes outliers but NOT the denominator attenuation**, so it is the wrong tool here
    (this is the sharper reason the mid-thread "swap to median" idea was wrong). The principled estimator
    is **Deming / errors-in-variables regression** with lambda = Var(x_err)/Var(y_err) (x_err known from
    quantization), reported with a **Fieller interval** (bootstrap under-covers at n~9, ~88% for nominal
    95%). But this is second-order to the data-quality problem: the honest output is a **range, not a
    point** (independently what the small-n + suspected-bimodal literature prescribes).
  - **DECISION: the lever is DATA quality, not the average.** Two fixes, both improving FUTURE data:
    (1) **collapse concurrent same-minute `wk` reads at capture** (a defensible single value per minute)
    so parallel-fleet noise stops fabricating `dw`; (2) **snapshot cumulative Anthropic `$` from the
    already-cached ccusage blocks at each history write** (no new hot-path spawn; fail-open; null on cold
    cache) so future `$/1% = delta(cost)/delta(wk%)` is computed over exactly-aligned intervals AND
    intervals where `wk` moved with ~$0 local cost (off-machine) can be excluded. Additive schema column
    (needs a migration primitive the store lacks today: `PRAGMA user_version` + `ALTER TABLE`); render
    path unchanged until weeks of clean aligned data exist, then recalibrate with Deming + Fieller.
  - **Follow-up (UX, deferred to a golden-touching change): present the `$` with honest imprecision.** *(Statusline part moot 2026-09-24: the statusline no longer shows a $; still applies to `status`.)* The
    statusline shows a whole-dollar figure (`report.USD`) that reads as precise; given the ~$13-30 band it
    should be coarsened or shown as a range (which the small-n literature also prescribes). Not done here
    (needs the golden refresh + a format call).
  - **Prior art: the %-to-$ fusion is novel; nothing to borrow.** ccusage has zero `rate_limit` awareness
    (maintainer-confirmed, its `$` is local token logs x a price table); other monitors either dollarize
    tokens OR show live-% pace, never both. Multiplying live weekly % by a calibrated `$/1%` is ccpool's
    distinguishing move, so the noise problems here are unsolved-by-anyone, not a re-implementation gap.
    (Claude Code only exposed `rate_limits` to the statusline in v2.1.80, ~Apr 2026 - this is all new.)
    Confirmed (Kaggle/HF/GitHub sweep, 2026-07-20): **no published dataset pairs the account-global
    weekly % with cost over time** -- nothing longitudinal, nothing containing the `seven_day` % at all
    (only local token/$ logs, or Anthropic's aggregate Economic Index). `Maciek-roboblog/Claude-Code-Usage-
    Monitor` has a local "warehouse" that persists `rate_limits` captures (survives CC's 30-day cleanup),
    but nobody has published theirs. So drift can't be back-tested externally, and the `$/1%` constant is
    account/plan-specific anyway (won't transfer): the only validation path is forward-accumulation of
    clean weekly windows on-account. ccpool logging `seven_day` + ccusage `costUSD` effectively *is* the
    first such dataset.
  - **PROTOTYPE (validated): the `wk%` IS recoverable; $/1% ~= $27, not $13-30.** Two principled steps:
    (1) **monotonic running-max within each `wk_reset` window** (used% is a cumulative meter -> non-decreasing
    within a window, so stale-low concurrent reads that dip below the running value are noise). This removes
    **17 spurious hard-falls (216 wk-points of fake drops)** that were each spawning a reclimb and
    DOUBLE-COUNTING `dw` -- the real deflation, now pinned. (2) **clip each window at its reset epoch**
    (samples still carrying a `wk_reset` after it fired are stale; one boundary ran 9.7d / 88h past its
    reset). Result over the 3 weekly windows: **$26.9 / $25.4 / $29.0, pooled $26.8** (in the historical
    band), per-run spread collapses **7x -> 1.14x**, jackknife CV **0.097 -> 0.025**, and the per-minute
    aggregation choice (max/median/last) stops mattering. Adversarial: largest bridged jump is +1 (no real
    reset masked); the only sustained drops (9-17 pts, 2-5% of window time) are the masked resets that clip
    removes.
  - **DRIFT-ROBUST design (Anthropic's algorithm is non-stationary -- monthly churn -- so DON'T assume it).**
    Extends `trust the live number, never model the mechanics` to the $ calibration. (a) The live %/pace is
    already drift-robust; only `$/1%` is fragile and it fails open. (b) BUT monotonic+clip couples to the
    CURRENT fixed-window semantics (non-decreasing within `wk_reset`); a rolling-window switch would make
    monotonic-max silently over-count, and the data already shows 2-5% violation. So the fix is monotonic+clip
    PLUS: **(1) recency** -- pool the last K~3 COMPLETE windows dw-weighted, not full history (current code
    pools everything = non-adaptive, blends regimes for however many days are on disk); the dedup is what
    makes per-window estimates reliable enough for recency to be safe rather than noise-chasing. **(2) guard**
    -- a window with a sustained decrease past a threshold (rolling-window / regime signal, distinct from the
    small masked-reset dips) or chaotic reset labels is degraded/excluded, not masked. **(3) self-doubt** --
    recent windows agree -> tight $; disagree -> widen the band or suppress the $ until two windows confirm a
    new level (regime transition). **(4) fail-open** stays the backstop (% only). Net: the calibration gets
    LESS confident exactly when drift is happening. Default **K=3 + widen-on-disagreement** (the one policy
    knob: adaptation speed vs stability). Implementation lands in `internal/calib/compute.go` (`wkRuns`/
    `splitRuns`), golden-touching.
  - **Steals from `Maciek-roboblog/Claude-Code-Usage-Monitor` (source-read, 2026-07-20).** It captures the
    same account-global `rate_limits` but is Python/token-limit-focused and gives ZERO help on our hardest
    problem -- concurrent conflicting %-reads (it is last-writer-wins), confirming monotonic+clip is novel.
    Two real steals: **(1) an out-of-range `used_percentage` sanitizer** -- its `_clean_pct()` defuses Claude
    bug #52326 (the `%` field sometimes leaks the `resets_at` EPOCH; also clamps 100-101 -> 100). ccpool has
    NO ingest clamp (verified); data is clean today (max wk=96) so it is LATENT, but an epoch value stored as
    `wk` gives `dw~1.78e9 -> $/1%~=$0`, tanking calibration -- and monotonic-max would LOCK the spike in for
    the window, so the sanitizer is a **prerequisite** for shipping the monotonic fix (fail-open: drop/skip
    a sample with `used_percentage` outside ~[0,101]). **(2) `PRAGMA user_version` schema gating** -- the same
    migration primitive the aligned-cost instrumentation needs, which the store lacks; bundle them. CHECK
    (unverified): Maciek nullifies the `%` once `now >= resets_at`; confirm ccpool's render does not show a
    stale weekly % in that gap. SKIP: the "ML/P90" prediction is one `quantiles()` call guessing a hidden
    TOKEN limit (not our target; marketing debunked), the hardcoded token-tier ladder, and the whole-file
    JSON warehouse (SQLite beats it). ccpool is ahead on smoothing/monotonicity/drift (it does none).
  - **SHIPPED (2026-07-20), TDD, reviews clean.** Implemented in four phases: (1) ingest sanitizer in
    `history.Prepare` (`sanePct`/`sanePctPtr`) dropping/clamping the #52326 epoch leak; (2) the
    monotonic+clip+guard+recency reconstruction in `calib/compute.go` (`runsFromPoints`/`boundaryRun`/
    `hasSustainedDecrease`/`combineWindows`), K=3 via `CCPOOL_CALIB_WINDOWS`; (3) a `PRAGMA user_version`
    migration in `store.openAt` + a nullable `ccusage_cost` column that `Prepare` fills from the
    cache-only `calib.CachedCumulativeCost` (captured, not yet consumed -- the aligned-delta recalibration
    awaits weeks of data); (4) past-reset weekly suppression in both statusline renders. Real-data proof:
    a forced recompute against a copy of the live DB moved the cache **$18.97 -> $27.74/1%**; the
    conformance goldens were byte-unchanged (behaviour-preserving on clean data); migration verified on the
    live DB's shape (v0->v1, column added, 57,997 rows intact). Review gate (code-reviewer +
    silent-failure-hunter + simplifier): no bugs; applied a `blocksCache` DRY extraction and hardened
    `hasColumn` to propagate a catalog-read error instead of guessing "absent". **Deferred:** the
    widen-`$`-to-a-range self-doubt (needs the readout UX + goldens; the minimal fall-back-to-newest
    self-doubt shipped) and the consumer that reads `ccusage_cost`.
  - Reaffirms the standing invariants: Anthropic's weekly weighting is undisclosed and reset-cadence has
    been buggy (subagent-burn resets, "72h" anomalies), so `trust the reported number, never model the
    mechanics` stands. Structural blind spot recorded: the CC statusline payload exposes only one
    `seven_day` (the All-models bucket); if hooks ever expose the per-model (Fable) bar, a per-bucket
    calibration becomes possible and is the cleanest future fix.

## Go 1.27 adoption + the macOS 13 floor (2026-08-21)

Go 1.27.0 shipped 2026-08. Bumped `go.mod` `go 1.26.5 -> 1.27.0`; CI, release builds and the
language version all move together because every workflow reads `go-version-file: go.mod`.

- **Superseded:** the `Go 1.26.5` pin recorded in "Go migration -- execution decisions
  (2026-07-10)" above. That entry stays as written; this one is the current state.
- **The `go` line is a floor, not a pin.** The local machine had been on go1.27.0 for weeks while
  CI still fetched 1.26.5, with no signal that the two had diverged. Worth knowing the next time a
  "works locally" bug shows up: check `go version` against `go.mod` first.
- **DECISION: accept a macOS 13 Ventura floor.** Go 1.27 dropped Monterey; the built darwin
  binaries now stamp `LC_BUILD_VERSION minos 13.0` (verified with `vtool -show-build-version` on a
  snapshot build). This strands macOS 12 users, mostly older Intel Macs.
  - **How many is that? Measured, not guessed.** The first draft defended this with a purely
    forward-looking argument ("staying on 1.26 costs us every future Go release"), which is true but
    was the wrong reason to reach for when the backward-looking number is one `gh api` call away:
    3 stars, 0 forks, and across all six releases `darwin_amd64` has **1 download, ever** (on
    v0.1.1, the release that SIGKILLed at launch, so plausibly a test of the author's own). For
    scale, Homebrew's own `HOMEBREW_MACOS_OLDEST_SUPPORTED` is **14**, two releases newer than
    Monterey, so a macOS 12 user's `brew` is unsupported before it ever reads our cask. The cost
    side is empirically ~0. Keep citing the number, not the intuition.
  - **Be precise about what it leaves them, which is less than it first appears.** The first draft
    of this entry said "the source path still works for them." It does not: the `go` directive is
    an enforced minimum (`GOTOOLCHAIN=go1.26.5 go build ./...` -> `go.mod requires go >= 1.27.0`),
    and Go 1.27 will not run on macOS 12 anyway, so `go install` is out too. What remains is v0.2.1,
    or a clone with the directive lowered to `1.26` -- the tree does still build and test clean that
    way under a real go1.26.5 (checked), but nothing in CI keeps it that way. README and CHANGELOG
    now say that rather than the comfortable version.
  - **Mechanism, not prose:** both casks carry `depends_on macos: :ventura`, so `brew` refuses
    the install instead of handing over a binary dyld would refuse to exec. GoReleaser's
    `dependencies:` only models cask/formula deps, so this goes through `custom_block` as raw cask
    DSL. Verified by generating the casks (`goreleaser release --snapshot`) and `ruby -c`-ing them.
  - **Two gaps in that guard, named because they are real and we are shipping anyway.** It is
    Homebrew-only: the README also points at the Releases page, and a raw tarball has nothing to
    check the OS, so that path gets a plain sentence in the README instead. And the guard fires on
    every `brew upgrade`, so a Monterey user sees a recurring error rather than a quiet pin at
    v0.2.1. Loud beats silent-and-broken, but that is the behaviour.

### The measured surprise: `encoding/json` v2 costs us 38% of the decode, ~4% of the command

1.27 re-backs `encoding/json` with the v2 engine. The release notes frame v2 as faster; for our
shape it is materially slower, and nothing but a benchmark would have caught it. Added
`internal/analyzer/analyzer_bench_test.go` (20k-line synthetic corpus, single file, sequential,
`-cpu=1`, M4 Pro, `-count=8`) to make it a standing tripwire. It carries a negative control: it
asserts the scan actually parsed before timing, because an mtime gate or a cutoff would otherwise
let it time an early return and report a flattering number.

| build | ns/op | MB/s | allocs/op |
| --- | --- | --- | --- |
| go1.26.5 | 37.6M | 137 | 864,858 |
| go1.27.0 (default) | 51.9M | 99 | 928,333 |
| go1.27.0 `GOEXPERIMENT=nojsonv2` | 37.6M | 137 | 864,858 |
| go1.27.0 `GOEXPERIMENT=nosizespecializedmalloc` | 54.7M | 94 | 928,333 |

Attribution is clean: `nojsonv2` reproduces 1.26.5 to the allocation, so **all** of the loss is the
v2 engine. The cost is in `rb.ParseObject`: a fresh `json.NewDecoder` + `UseNumber` per line
decoding into `map[string]any`, which is the slowest shape v2 has.

Read the malloc rows carefully, because the obvious summary is wrong. Size-specialized allocation
is worth 5.1% **on the v2 path** (54.7M -> 51.9M), but it buys nothing on the other one: rows 1 and
3 are identical to the allocation, so with the v2 engine off, 1.27 and 1.26.5 perform the same. On
this workload the malloc win exists only to partly refund allocations that v2 itself added. An
earlier draft here said "separately worth ~5%", which reads as a free win that would apply anywhere;
the table never supported that.

**Then we measured the actual command, and the 38% mostly evaporated.** Against the live corpus
(8357 files, 4.7 GB; median of 9, page cache warm, `ccpool review N`):

| window | share of corpus past the mtime gate | go1.26.5 | go1.27.0 | delta |
| --- | --- | --- | --- | --- |
| 7d (default) | ~10% | 209ms | 214ms | +2.4% |
| 30d | ~44% | 770ms | 805ms | +4.5% |
| 60d | ~78% | 1302ms | 1357ms | +4.2% |
| 3650d | 100% (nothing gated) | 1810ms | 1884ms | +4.1% |

**The obvious explanation for that gap is wrong, and the last row is what proves it.** The first
draft of this entry said the delta shrinks because `review` "mtime-gates most of the corpus away".
If that were the cause, the delta would climb as the window widens. It does not: gating nothing at
all still gives +4.1%. What actually keeps the decode a minority of wall time is the
`bytes.Contains(line, tokLit)` pre-filter (`tokLit` is declared at `internal/analyzer/analyzer.go:60`), which rejects most
lines before any parse, plus I/O and the fan-out across cores. Keep the 3650d row: it is the row
that answers "but what about a user whose corpus is all inside the window?" (+4.1%, not +38%).

Both numbers are worth keeping. The microbenchmark is the sensitive instrument that says *what
changed*; the end-to-end run says *whether anyone cares*. Reporting only the first would have
turned a 5ms difference into a scary changelog entry, which is why the changelog reports the 5ms and
not the 38%.

**The other cost, which the first draft of this ledger omitted: the binary grew.** Same release
flags (`CGO_ENABLED=0 -trimpath -s -w`), both toolchains: 7,458,994 -> 7,879,250 bytes, **+420 KB
(+5.6%)**. `docs/standards/go.md` states "small static binary is the goal", so a size regression
belongs in the ledger next to the time one. (Watch for this trap when measuring: an early
comparison here read +6.9% purely because the 1.26 build omitted `CGO_ENABLED=0`. Build both sides
with identical flags or the number is fiction.) Weight it honestly, though: "Post-v1 architecture
-- measured options (2026-07-10)" above already ruled that **binary size is not sacred**, calling
1 MB vs 5 MB noise for a `brew`/curl install while accepting a +4.72 MB dependency as a live
option. 420 KB is under a tenth of what that entry called noise. Worth measuring and tracking,
not worth deciding on.

- **Accepted, no mitigation needed.** `review` is an on-demand diagnostic, not the fail-open hot
  path (`warn`/`statusline` do no bulk decoding), and 5ms on its default window is invisible.
- **Net verdict, stated plainly:** on measured merits alone 1.27 is a small regression for this
  program (`review` +4%, and nothing in 1.27 that ccpool uses; the +420 KB is noise by this
  ledger's own standing rule). What justifies taking
  it is not a benefit, it is the cost of NOT taking it: staying behind compounds, and the platform
  we give up has ~0 users. Record it that way rather than pretending there was a win.
- **REJECTED: pinning `GOEXPERIMENT=nojsonv2` in the build.** Tempting when the number was 38%,
  clearly wrong at 5ms. It is also a deadline rather than a fix (the experiment is documented as
  slated for removal) and would make our shipped binary diverge from the stdlib everyone else
  tests against. If the scan ever does need the time back, fix `internal/rb` (a `jsontext`-based
  or hand-rolled parse of the handful of fields we actually read) rather than pin the toolchain.
- Conformance goldens were byte-unchanged across the bump, and no golden embeds JSON error text
  (checked), which is the documented place v1-over-v2 compat is allowed to differ.

## Statusline: native prompt_cache, a 7-day week, no $ (2026-09-24)

- **The transcript-tail cache scraper is retired.** Claude Code 2.1.251 added a `prompt_cache`
  object to the statusline payload (`warm`, `ttl`, `expires_at`, `hit_ratio`,
  `recache_tokens_if_cold`, miss causes), and re-renders the line when `expires_at` passes. That
  supersedes the "cacheState kept" entry above: the scraper existed only because the payload had no
  cache state. Older Claude Code simply shows no cache segment (fail open). Reproduce:
  `sqlite3 ~/.ccpool/ccpool.db "select payload from snapshots order by captured_at desc limit 1" | jq .prompt_cache`.
- **No "cost to rewarm" readout.** `recache_tokens_if_cold` tracks `ctx % x window size` closely
  (503,582 vs `ctx 50% 1M` on a live session), so `ctx` already says what going cold costs. Turning
  it into dollars would need a per-token price, which we don't hand-roll.
- **Cache is always shown, dim until under 15 min left** (then yellow, red under 3, `cold`). A
  conditional segment made the line jump mid-glance and hid which TTL you're on (on 1h you only
  ever saw `cold`); dimming keeps the every-turn `59m left` out of the way, and the colour change
  is the alert.
- **The weekly meter is 7 cells, filled in order by cumulative use** (was a 14..40-cell horizontal
  bar sized from `COLUMNS`). Each cell is a seventh of the week and fills bottom-up (`▁..█`). When
  use is ahead of pace by the rule `--embed`'s arrow uses (`round(used - pace) >= 1`, pace from
  `pool.GetPace`), the cells holding use past the pace point are red, so the line can't contradict
  `status`/`warn`; `TestWeekCellsRedAgreesWithPoolPace` sweeps all three profiles for that. A first
  cut reddened only past the pace at the END of today ("eaten into tomorrow"); an adversarial review
  showed that disagrees with every other surface by up to a day's allowance (hundreds of cases
  under `weekdays`/`workhours`), so it was dropped. Tried in Claude Code itself: background colours
  do render, but a grey track read as heavy dark blocks on a light theme, and a non-tty statusline
  can't detect the theme, so empty cells are dim dots. A per-day sparkline (each cell = that day's
  own use) was the alternative; it answers "how did I spend the week", which belongs in
  `status`/`rhythm`, not a glance while working.
- **No $ on any statusline, and no `day N%`.** Two cold reads (Haiku, no ccpool context) both took
  `$1.4k` for money spent this week, the reverse of its meaning, and neither could read `day 20%`.
  Neither Anthropic's nor OpenAI's usage page shows money either. `--embed` drops it too (now
  `pool 45% +2↑`); the misreading doesn't depend on which line it's in. This narrows the
  positioning above: the $ value of the pool lives in `status`/`review`, and the statusline is a
  pace gauge. The detached calibration warm-up stays: `status`, the history `ccusage_cost` column
  and the daily DB backup still ride on it. Labels now say what they are: `5h-ses` (Anthropic's
  usage page calls it the session; `ses` alone read as the Claude Code session), `↻` before reset
  countdowns, `cache 6m left` (an hourglass `⏳` didn't disambiguate age from time left in a second
  cold read; the word does).
- **Not shown, because the payload lacks it:** the separate per-model weekly limit (Fable) and a
  subscriber's extra-usage spend. `rate_limits` pins at 100 (history: `ses` hit exactly 100 twelve
  times, never above); `spend_limit` exists only behind a Claude apps gateway. Claude Code shows its
  own "Now using extra usage" notice.
- **UI pass (ui-design-craft).** Red now means one thing on the weekly segment: ahead of pace. The
  weekly % (full line and `--embed`) lost its 75/90% threshold colour, which fired on 97% used an
  hour before reset. The red cells get a redundant text cue, `+4↑`, so pace survives
  colour-blindness and NO_COLOR (colour alone fails WCAG 1.4.1). Secondary text (reset countdowns,
  window size, a far-off cache) is dim so the numbers you act on lead. The old teal `#56B6C2`
  measured 2.1:1 on a light terminal, under WCAG 1.4.11's 3:1 for graphics (see the next bullet for
  where the bar colour ended up). `ctx` and `5h-ses` keep their thresholds: those are hard
  limits, not pace.
- **Ambient by default.** Labels, countdowns and every healthy value are dim, so anything at full
  strength means "look at me": `ctx`/`5h-ses` values when yellow or red, the cache under 15 min, the
  week % and `+N↑` when ahead of pace. The week bar is dim too while on pace, red past it: a
  coloured "healthy" fill was the one colour on the line that didn't mean "look", fill vs empty is
  already carried by shape (blocks vs dots), grey vs red differs in lightness as well as hue (better
  for colour-blind readers than teal vs red), and a dim block follows the terminal's own grey, which
  retires the light-theme contrast problem. `CCPOOL_BAR_COLOR` still overrides it. Dim (SGR 2) is
  terminal-defined, so if it reads too faint on some light theme, the fallback is dimming only
  labels and separators. `--embed` keeps its own layout (it sits in someone else's line) but shares the palette: `+N↑`
  red when ahead, the behind-pace `-N↓` dim.
- **Uniform ` · ` separators and fixed-width fields.** The two-space gap that grouped `ctx` with
  `cache` read as an uneven space, not a grouping, so every segment is joined by ` · `. Values that
  change width (`9%` -> `10%`, `58m` -> `9m`) shifted every segment after them, so percentages pad
  to two digits and durations zero-pad clock-style (`↻0h15m`, `↻4d00h`, `cache 09m left`), and a reset
  switches to the day form from 10h (`↻0d23h`, since `↻23h59m` is 6): every reset is exactly 5
  wide for any real window, with no visible double spaces (`TestResetInFixedWidth`). 99% -> 100%
  and the `+N↑` cue appearing still shift the line; those are state changes, not countdowns. Rejected: spreading segments across the
  terminal (flexbox `space-between`, ccstatusline's "flex mode"). It puts ~125 empty columns
  between `ctx` and `wk` on a 200-column terminal, and filling `COLUMNS` exactly risks a wrap onto
  a second row if one glyph's width is miscounted. Stable positions come cheaper from fixed widths.

## Limit weighting by token type and model: measured, mostly confirms (2026-10-01)

No code change; recorded so the next attempt starts from here. Data: 243 five-hour windows
(Jul 2 to Oct 1) from `history`, 241k local requests from `~/.claude/projects/**/*.jsonl` (deduped
on `message.id` + `requestId`), and 1.9k off-machine news-digest calls (`model_calls` from its
`bin/db-clone` + `bin/psql`; `bin/ops usage` and `bin/usage` lack per-call timestamps).

- **Method.** Per window (grouped by `ses_reset`, 10 min jitter tolerance): y = peak `ses`; X =
  tokens from window start to that peak, by model family (opus / sonnet+haiku / fable) x kind
  (write = input + cache creation, cache read, output). Dropped windows with a mid-window drop of 5+
  points, a peak under 5%, or straddling a plan change. NNLS, no intercept, 5-fold CV R^2,
  bootstrap 5-95% intervals, split by regime (before/after the Sep 14 +25% change). Negative
  control: shuffled y scores CV R^2 < 0 while the real fit reaches ~0.67, so the harness isn't
  manufacturing signal.
- **Robust: cache reads barely count.** Opus cache read 0.008 (0-0.017) %5h/Mtok vs cache write
  2.8 (1.7-4.3); dropping cache reads costs ~no CV R^2 in either regime. That is ~1/300 of a write
  where API list pricing implies ~1/20 (pricing structure quoted from memory, not re-checked). Cache
  reads were 41B of 42B Opus tokens and most of ccusage's `$`, so `$/1%` drifts with how
  cache-heavy a week is; this is the mechanism behind the "$13-30, not identifiable to a point"
  finding above. The `$` stays a readout, as decided.
- **Not identified:** write vs output (collinear; the two regimes swap which one carries the load),
  and per-model weights (fable reads heavier than opus in both regimes but intervals include 0;
  sonnet+haiku came out heavier than opus, implausible, likely overlap with opus-heavy windows).
  Needs more varied data, e.g. a deliberate sonnet-only stretch. The $100 period had 2 clean windows.
- **Plan change observations (n=1 each).** Downgrade $200 -> $100 (Oct 1 00:21) zeroed both
  counters; upgrade back (22:24) zeroed `ses` and moved `wk` 33 -> 6 with `wk_reset` unchanged. The
  Sep 15 +25% change rescaled `wk` 48 -> 39 (= 48/1.25), so a rescale reading of the upgrade implies
  a ~5.5x weekly pool; the `ses`/`wk` slope ratio (~3.9 on $200, ~8.7 on $100) with the advertised
  4x session ratio implies ~1.8x, matching public reports (1.5-2x, finopsllm 2026-09-27). Unresolved.
- **Off-machine usage is small:** news-digest is ~$5/day API-equivalent (~0.25 wk-points/day);
  claude.ai's usage-by-product page showed 100% Claude Code, so nothing else draws the pool.

## Statusline: the weekly segment becomes claude.ai's bar with a now tick (2026-12-08)

Supersedes the 7-day-cells weekly meter above. Reached by a dozen demo rounds rendered in a real
Claude Code statusline and judged by the user; the rejected options are listed so they aren't retried.

- **Shape:** `wk ▄▄▄▄▄▄│▁ 72% ↻1d05h 11%↓`. An 8-cell bar of % used: half-height `▄` fill ending in
  a `▖` half cell, thin `▁` track on the same baseline, thin `│` tick where an even pace puts you
  now. It is claude.ai's usage bar ("Now: day 6 of 7") at terminal scale. Fill past the tick is red.
- **Why half-height:** the terminal draws block elements as boxes the full cell height, so `█` and
  the eighth-left blocks are heavy slabs taller than the text; dim fill washes out on dark themes.
- **Verdict last, as `N%↓` / `N%↑`:** the gap in the allowance's own unit. Under is plain (it is the
  headroom the user wants to see; "on track" hid 10 points), over is red, and yellow when
  `pool.BurnDown` fires (that much would go unspent at reset; spend it before `↻`). Nothing when on
  budget (the fill meets the tick) or at 100% (the red `100%` and `↻` say it).
- **Fixed widths:** `%2d%%` and the 5-rune `↻` sit before the verdict, so only the verdict's last
  cell or two ever moves. The `↻` is always shown, so the yellow state adds no tail.
- **Rejected:** a gauge centred on the gap (needs a legend), a zoomed bar, history or sparklines,
  hours-left estimates (use can burn far faster than pace), `·` separators, braille (taller than a
  line), box-drawing weight contrast, "on track", "N under pace" (jargon), "budget" words and "used"
  (the arrow already marks the second number). Colour hysteresis at the yellow threshold is skipped:
  it only flips a colour now, and stateless keeps the hot path write-free.

## No code comments in Go; only tool directives (2026-12-08)

- Go source carries comments only for tools: `//go:` directives, `//nolint`, `//lint:ignore`,
  generated-code headers. `make comments` (ast-grep, `.ast-grep/rules/no-comments.yml`) fails on
  anything else; sqlc's generated `internal/store/db` is excluded since it is regenerated.
- Why: prose beside code goes stale without failing anything. Decisions live here, the why of a
  change lives in its commit, and both are append-only, so a reader can tell when each was true.
- The ~1,800 removed comment lines are in this change's commit; `git show` it, or `git log -S`
  on a line, to recover a rationale. Anything still load-bearing belongs in an entry here.

## Layers hold with no known violations; time comes from main (2026-12-08)

- **Domain packages take values.** pool, profile, runway, history and burn read no env, store or
  clock. The surface reads them: `settings` turns env into domain values (rules, profile, runway
  thresholds, history interval), `store.LoadSnapshots` and the status envelopes load data, and the
  statusline does history's reads in the order history used to. Pure functions over plain values,
  not interfaces: AGENTS.md's no-DI rule holds.
- **Three packages were in the wrong layer, not wrong in their code.** analyzer and rhythm walk
  transcripts and render their own commands, so they are surfaces. calib wraps ccusage and its
  cache in the store, so it is infra, like store. Each move removed violations without code.
- **go-arch-lint lists no known violations.** Any new edge against the layering fails the gate.
- **`time.Now()` only in main.go** (plus the corrupt-database quarantine name in store, a
  uniqueness token). `make ast` fails elsewhere; tests are exempt. `make comments` is now `make ast`,
  one ast-grep scan for both rules.

## 2026-12-08: The statusline turns red at 1 point over pace, tighter than Rules.Ahead

- **Decision:** the weekly bar and its `N%↑` go red at +1 point. `check`, `warn`, `run` and `status`
  keep `Rules.Ahead` (more than the 3-point margin) for nudges and downshifts.
- **Why:** the user's call. The bar is a glanceable early signal; the other surfaces act on it, so
  they keep the margin that stops them from nagging. `ccpool status` can say "on pace" at +2 while
  the bar is red; that gap is intended.

## 2026-12-08: The week is 7 day cells again, with red that scales, and pixels where the terminal allows

- **Supersedes:** the 8-cell bar with an inserted pace tick, and, for the bar only, "red at 1 point"
  above. The `N%↑` number still turns red at +1.
- **Decision:** the week is 7 cells, one day's share each, filled to 8 heights. An empty cell up to
  today is a dim `▁` (budget you can still spend); a later one is `·`. Over pace, red marks only
  spending past the pace point, and its shade deepens from a pale rose at +1 to full red at +10.
  When spending passes the top of today's cell, that cell splits: neutral up to the pace level, red
  background above. On Rex, outside any multiplexer, the bar is drawn as a 7-cell image instead:
  the statusline uploads a PNG with the Kitty graphics protocol to Claude Code's own terminal device
  and prints Kitty Unicode placeholders, which Claude Code passes through. `CCPOOL_PIXELS=0` turns
  it off. Every failure falls back to the text bar.
- **Why:** the 8-cell bar hid where you are inside today: a cell was an eighth of the week and could
  only be full or half full, and the tick moved by a whole slot at midnight. A whole red cell for a
  2-point overage was a bigger warning than the overage. Claude Code strips Kitty, iTerm and sixel
  images from statusline output (tested on 2.1.340), and runs the command without a controlling
  terminal, so the upload goes to the terminal device of the nearest ancestor that has one.
  Kitty and Ghostty use the same protocol but are untested through Claude Code; Herdr and tmux
  can't be checked from a statusline, so they get text.

## 2026-12-08: Pixel-bar terminals come from a built-in list plus a one-time check in init

- **Decision:** the statusline draws the image bar on Rex, kitty and Ghostty without asking. On any
  other terminal, `ccpool init --apply` sends a Kitty graphics query, draws a test bar and asks the
  user whether they see it; a yes is saved by terminal name in `~/.ccpool/pixel-terminals`. A
  multiplexer counts only if it is the terminal that passed: Rex inside tmux stays text unless tmux
  itself was approved.
- **Why:** the statusline can't query the terminal (the reply would arrive as Claude Code's
  keystrokes), and the query alone doesn't prove Unicode placeholders render, which the bar needs.
  `brew upgrade` doesn't run init, so the built-in list carries upgraders on terminals whose own
  docs confirm placeholders (kitty 0.28+, Ghostty), plus Rex, checked by hand. WezTerm, Warp,
  Zellij and VS Code had no placeholder support in their trackers in December 2026. Names, not
  versions, are saved, so a terminal update doesn't silently drop the image.

## 2026-12-08: kitty leaves the built-in pixel list; a multiplexer is the terminal it names

- **Supersedes:** the built-in list and the multiplexer rule in the entry above.
- **Decision:** only Rex and Ghostty draw the image without the init check. kitty goes through the
  check. Inside tmux, Herdr, Zellij or screen, the terminal is named after the multiplexer, so
  the check tests it, and Rex inside screen is "screen", not "rex".
- **Why:** Unicode placeholders arrived in kitty 0.28, distributions still ship older kitty, and
  kitty sets no version variable to gate on. Ghostty has had them in every release since 1.0.
  Zellij and screen don't set TERM_PROGRAM, so the old rule named the outer terminal and could
  never approve them.

## 2026-12-08: The Herdr app draws the image; the Herdr TUI goes through the check

- **Supersedes:** "a multiplexer is the terminal it names" for the Herdr app only.
- **Decision:** a terminal with `TERM_PROGRAM=ghostty`, `TERM=xterm-256color` and
  `HC_TERMINAL_ID` set is the Herdr desktop app, and draws the image with no check. The Herdr
  TUI (`TERM_PROGRAM=herdr`) goes through `ccpool init --apply` like any multiplexer.
- **Why:** the app renders with libghostty-vt, decodes Unicode placeholders itself, and answers
  the Kitty query with OK, on by default since app 0.1.10; its core rewrites TERM_PROGRAM to
  ghostty and sets HC_TERMINAL_ID. The TUI runs inside another terminal and redraws images there
  without asking whether that terminal can draw them, so in Terminal.app or VS Code the bar would
  be blank; the check stops that.
- **Limits:** the app's version isn't visible to programs (TERM_PROGRAM_VERSION is the bundled
  Ghostty's), so app builds before 0.1.10 would show a blank bar; the app updates itself, and
  `CCPOOL_PIXELS=0` turns the image off. A terminal opened from an app shell keeps HC_TERMINAL_ID;
  a VTE or Konsole variable, or a TERM other than xterm-256color, sends it to the text bar.
  A GUI terminal that keeps TERM_PROGRAM, HC_TERMINAL_ID and TERM=xterm-256color, such as a
  256-colour xterm opened from an app shell, still looks like the app; that is accepted, as for
  Rex.

## 2026-12-08: The week turns red only when the pace warning fires

- **Narrows:** "Ambient by default" (red whenever ahead of pace).
- **Decision:** the week %, the `N%↑` figure and the over-pace part of the bar use colour only when
  `pool.Rules.PaceWarn` is true: more than 3 points ahead with more than 12 hours to the reset,
  the same rule as the mid-turn `warn` hook and `check`. A smaller lead, and any figure under pace,
  stays dim. A used-up week stays red; a week that will forfeit pool at the reset stays yellow.
  The red fades in from the margin (pink at 3 points ahead, full red 9 points later), and the
  `N%↑` figure uses the same shade as the bar.
- **Why:** at 1 point ahead the line was red most of the week, so red no longer meant "look". The
  week % and the under-pace figure also printed at full strength in every state since the bar
  redesign (d1b09be), against the "Ambient by default" rule; they are dim again.

## 2026-12-11: The image bar marks pace with a pill, not stripes

- **Decision:** in the image bar, today's pace point is a white pill with a black border (38x18 px
  of the 280x84 image, 3.5 px rim), centred on today's column and overhanging it by 4 px a side;
  always shown. Columns are 30 px wide with 3 px corners in grey 150; the track is grey 128 at
  ~26% alpha in today's column (~16% in a partly filled day); empty past days are a short grey
  128 baseline and future days a round dot. The red past pace is unchanged. The text bar is
  unchanged.
- **Why:** the image can't know the background (Claude Code's theme is `auto` and the statusline
  can't query the terminal). The old dark/light/dark stripes lost their light middle on a white
  background and read as two black lines, and the old greys (178 fill, near-white track) were
  ~2:1 on white against ~10:1 on black. A closed pill reads as a dark ring on white and a white
  bead on dark; grey 150 and a mid-grey track sit about as far from white as from black. The
  overhang lets the pill's rim meet the background, so it reads even over the faint track.
- **How:** chosen by the user from design rounds with agy (Gemini 4 Hydrogen) and Fable; this is
  Fable's "A. Pill refined". An earlier version cut a transparent divider through the column at
  pace; the pill covered nearly all of it, so it was dropped.
- **Size:** the PNG is written as an indexed-colour (palette) PNG, with antialiasing rounded to
  8 coverage steps. The upload is a non-blocking write to Claude Code's tty: an RGBA PNG of ~900
  bytes came back short and the statusline fell back to the text bar. Hard edges fit as RGBA but
  drew a lumpy 3.5 px rim, which the user rejected. Palette plus 8 steps keeps every case at or
  under ~605 bytes (0.5.0's bar was ~475); a test holds them at 700 or less. Rex drew the
  palette PNG live.
- **Rejected:** a claude.ai-style horizontal bar (the user prefers the 7 day columns), a blue
  marker or dot, a pill coloured by guessing the theme, triangles in several shapes and
  placements, a circle, hiding the marker while red shows, LED bricks, a ghost "pace shadow"
  tower, a diamond pin, a side wedge, an outlined "vessel" for today (with or without wider
  today and narrower history), a grey "eyelet" ring, and the moonshots: a sliding week under a
  fixed pin ("Drift"), a run-dry forecast ("Runway", liked but too clever), a burn-up chart and a
  staircase.

## 2026-12-22: The image bar fades every unused day up to today

- **Narrows:** "The image bar marks pace with a pill" (the track and the baseline only).
- **Decision:** in the image bar, a cell that is not full and is either up to today or partly used has
  a grey 128 track at ~26% alpha, one strength for all. A cell after today with no use is a dot. The
  dashes are gone. The pill, the fill and the red are unchanged.
- **Why:** the track sat behind today and the partly used day only, at two strengths, and looked like
  a mistake. Now faded up to the pill means "could have been used by now" and a dot means "not yet".
- **Prior art (read in source, 2026-12-22):** claude-hud, ccstatusline, claude-powerline and CodexBar
  all draw the unused part evenly along the whole bar; the last three can mark pace in it. None
  tells "behind" from "not yet", so the dots stay.
- **Text bar unchanged:** it has no pill, so its `▁` against `·` is still what shows where today is.
- **Goal, in the user's words:** "a quick visual indicator". The numbers beside it carry the
  precision.
- **Rejected in the same rounds:** no tracks at all, with a dot for every unstarted day; tracks on all
  seven; cells or columns filling sideways with a vertical marker, with or without the gap to pace
  coloured; a white dot for today in place of the pill; a stream whose width is the spend rate; moon
  phases; a tilting horizon; a strap from use to pace; two rings; no bar at all; and no pill with the
  whole fill in the verdict colour (too flashy: only use past pace turns red).
