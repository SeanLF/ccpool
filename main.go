package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"slices"
	"time"

	"github.com/SeanLF/ccpool/internal/analyzer"
	"github.com/SeanLF/ccpool/internal/configcmd"
	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/initcmd"
	"github.com/SeanLF/ccpool/internal/rhythm"
	"github.com/SeanLF/ccpool/internal/run"
	"github.com/SeanLF/ccpool/internal/status"
	"github.com/SeanLF/ccpool/internal/statusline"
	"github.com/SeanLF/ccpool/internal/store"
	"github.com/SeanLF/ccpool/internal/warn"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

//go:embed skills/checking-usage/SKILL.md
var checkingUsageSkill []byte

func main() {
	os.Exit(dispatch(os.Args[1:]))
}

func dispatch(args []string) int {
	now := time.Now().Unix()

	cmd := ""
	if len(args) > 0 {
		cmd = args[0]
	}

	if len(args) > 0 && wantsHelp(args[1:]) {
		if h, ok := commandHelp[cmd]; ok {
			fmt.Println(h)
			return 0
		}
	}

	switch cmd {
	case "", "status":
		printLines(os.Stdout, status.Status(now))
		return 0
	case "check":
		lines, code := status.Report(now)
		printLinesToCode(lines, code)
		return code
	case "statusline":
		embed := hasFlag(args[1:], "--embed") || hasFlag(args[1:], "--compact")
		statusline.Command(now, embed)
		return 0
	case "__warm-calib":
		statusline.WarmCalib(now)
		return 0
	case "warn":
		warn.Hook(now)
		return 0
	case "run":
		if err := run.Run(args[1:], now); err != nil {
			if errors.Is(err, run.ErrUsage) {
				return 2
			}
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "review":
		analyzer.ReviewCommand(args[1:], now)
		return 0
	case "rhythm":
		printLines(os.Stdout, rhythm.Report(now))
		return 0
	case "init":
		initcmd.SetSkill(checkingUsageSkill)
		if err := initcmd.Run(args[1:], now); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}

		lines, code := configcmd.Init(args[1:], now)
		printLinesToCode(lines, code)
		return 0
	case "config":
		return configCommand(args[1:], now)
	case "prune":
		return prune(args[1:], now)
	case "version", "--version", "-v":
		c, d := commit, date
		if bi, ok := debug.ReadBuildInfo(); ok {
			c, d = vcsStamp(bi.Settings, c, d)
		}
		fmt.Printf("ccpool %s (%s, built %s)\n", version, c, d)
		return 0
	case "help", "--help", "-h":
		usage(os.Stdout)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "ccpool: unknown command %q. Run `ccpool help` for usage.\n", cmd)
		return 2
	}
}

func configCommand(args []string, now int64) int {
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}

	var lines []string
	var code int
	switch sub {
	case "show":
		lines, code = configcmd.Show(now)
	case "init":
		lines, code = configcmd.Init(args[1:], now)
	default:
		fmt.Fprintf(os.Stderr, "ccpool: unknown config subcommand %q (want show or init). Run `ccpool help` for usage.\n", sub)
		return 2
	}

	printLinesToCode(lines, code)
	return code
}

func prune(args []string, now int64) int {
	s, _ := store.Open()
	if s != nil {
		defer s.Close()
	}
	n := statusline.PruneCaches(s, now)
	msg := fmt.Sprintf("pruned %d stale snapshot(s)", n)
	if hasFlag(args, "--history") {
		keep := env.Float("CCPOOL_HISTORY_KEEP_DAYS", 30)
		removed, _ := initcmd.PruneHistory(s, now, keep)
		msg += fmt.Sprintf("; compacted %d old history row(s)", removed)
	}
	fmt.Printf("ccpool: %s\n", msg)
	return 0
}

func printLines(w io.Writer, lines []string) {
	for _, l := range lines {
		fmt.Fprintln(w, l)
	}
}

func printLinesToCode(lines []string, code int) {
	w := os.Stdout
	if code != 0 {
		w = os.Stderr
	}
	printLines(w, lines)
}

func hasFlag(args []string, flag string) bool {
	return slices.Contains(args, flag)
}

func usage(w io.Writer) {
	fmt.Fprint(w, `ccpool -- get the most out of your fixed Claude subscription pool.

Usage: ccpool <command> [args]        (no command -> status)

Commands:
  init [--apply]     wire ccpool into Claude Code (dry-run diff by default; --apply writes) and
                     seed ~/.ccpool/ccpool.json from your detected rhythm (same dry-run/--apply).
  config show        effective value of every setting + which layer supplied it (env/file/default).
  config init        (re-)seed ~/.ccpool/ccpool.json from your detected rhythm; dry-run by default,
                     --apply writes, --force re-detects and overwrites instead of fill-missing-only.
  status             % used, ~$ API-equiv left, and pace vs how far through the week you are.
  check              time + budget + a keep-going/stop VERDICT, for long or autonomous loops.
  rhythm             your circadian work rhythm + a suggested pace profile (read-only).
  run -- <cmd...>    run <cmd>, downshifting subagent model/effort when you're ahead of pace.
  review [days]      retrospective: did you use the right model for the work? (default 7d)
  statusline         render the Claude Code statusLine; bare in a terminal shows a preview.
  statusline --embed compact weekly % + pace only, to embed in another statusline (e.g. a
                     ccstatusline custom-command widget). Keep your line, add ccpool's gauge.
  warn               Claude Code hook: warn mid-turn on pace / 5h / context (stdin = payload).
  prune [--history]  delete stale snapshot rows (add --history to also compact old history rows).

Run 'ccpool <command> --help' for details on any command.
  version            print version, commit, and build date.
  help               this message (also -h, --help).

Pace knobs:  CCPOOL_PACE_PROFILE=even|weekdays|workhours|custom · CCPOOL_WORK_DAYS=0-6 ·
             CCPOOL_WAKE_HOURS=9-17 · CCPOOL_CLOCK=24|12|auto
Full reference + env vars: see the README.
`)
}

func vcsStamp(settings []debug.BuildSetting, commit, date string) (string, string) {
	if commit != "none" {
		return commit, date
	}
	vcs := map[string]string{}
	for _, s := range settings {
		vcs[s.Key] = s.Value
	}
	rev := vcs["vcs.revision"]
	if rev == "" {
		return commit, date
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if vcs["vcs.modified"] == "true" {
		rev += "+dirty"
	}
	if t := vcs["vcs.time"]; t != "" {
		date = t
	}
	return rev, date
}
