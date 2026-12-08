package run

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/SeanLF/ccpool/internal/env"
	"github.com/SeanLF/ccpool/internal/fmtx"
	"github.com/SeanLF/ccpool/internal/pool"
	"github.com/SeanLF/ccpool/internal/rb"
	"github.com/SeanLF/ccpool/internal/report"
	"github.com/SeanLF/ccpool/internal/store"
)

var ErrUsage = errors.New("ccpool run: no command")

const (
	subagentModelKey = "CLAUDE_CODE_SUBAGENT_MODEL"
	effortKey        = "CLAUDE_CODE_EFFORT_LEVEL"
)

func mode() string {
	return strings.ToLower(env.String("CCPOOL_DOWNSHIFT", "auto"))
}

func margin() float64 { return env.Float("CCPOOL_PACE_MARGIN", 3) }

func coast() int64 { return env.Int64("CCPOOL_COAST_SECS", 43200) }

func fiveHCap() float64 { return env.Float("CCPOOL_5H_CAP", 85) }

func dmodel() string { return env.String("CCPOOL_DOWNSHIFT_MODEL", "haiku") }

func deffort() string { return env.String("CCPOOL_DOWNSHIFT_EFFORT", "low") }

func DownshiftEnv(now int64) (map[string]string, string) {
	s, _ := store.Open()
	if s != nil {
		defer s.Close()
	}

	wk, ok := report.ResolveWeekly(s, now)
	if !ok || wk.Confidence == report.Stale {
		return map[string]string{}, "no usable usage data -> no downshift (fail open)"
	}

	p := pool.GetPace(wk.Used, wk.Reset, now)
	snaps := pool.LoadSnapshots(s)
	fh, fhOK := pool.FiveHour(snaps, now)
	age, ageOK := pool.DataAge(snaps, now)
	if !ageOK {
		age = 0
	}
	fhHot := fhOK && age <= pool.Stale() && fh.Used >= fiveHCap()

	tag := ""
	if wk.Confidence == report.Estimated {
		tag = " est"
	}
	dm, de := dmodel(), deffort()
	down := map[string]string{subagentModelKey: dm, effortKey: de}
	m := margin()

	switch {

	case fhHot && p.Delta <= m:
		return down, fmt.Sprintf("5h at %d%% (%d%% wk%s) -> downshifting subagents to %s/%s",
			rb.RoundToInt(fh.Used), rb.RoundToInt(wk.Used), tag, dm, de)

	case p.ToReset < coast():
		return map[string]string{}, fmt.Sprintf("%d%% used%s, reset in %s -> no downshift (burn it)",
			rb.RoundToInt(wk.Used), tag, fmtx.Dur(p.ToReset))
	case p.Delta > m:
		return down, fmt.Sprintf("pace +%dpts (%d%% used%s) -> downshifting subagents to %s/%s",
			rb.RoundToInt(p.Delta), rb.RoundToInt(wk.Used), tag, dm, de)
	default:
		return map[string]string{}, fmt.Sprintf("%d%% used%s, %s -> no downshift",
			rb.RoundToInt(wk.Used), tag, report.PacePhrase(p))
	}
}

func Run(args []string, now int64) error {
	cmd := splitCmd(args)
	if len(cmd) == 0 {
		fmt.Fprintln(os.Stderr, "usage: ccpool run -- <command...>")
		return ErrUsage
	}

	if mode() == "off" {
		return execPassthrough(cmd, nil)
	}

	if _, set := os.LookupEnv(subagentModelKey); set {
		fmt.Fprintln(os.Stderr, "[ccpool] "+subagentModelKey+" already set -> leaving it")
		return execPassthrough(cmd, nil)
	}

	env, msg := DownshiftEnv(now)
	if mode() == "advise" {
		suffix := ""
		if len(env) > 0 {
			suffix = " (advise mode -> not applied; CCPOOL_DOWNSHIFT=auto to enforce)"
		}
		fmt.Fprintf(os.Stderr, "[ccpool] %s%s\n", msg, suffix)
		return execPassthrough(cmd, nil)
	}
	fmt.Fprintf(os.Stderr, "[ccpool] %s\n", msg)
	return execPassthrough(cmd, env)
}

func splitCmd(args []string) []string {
	for i, a := range args {
		if a == "--" {
			return args[i+1:]
		}
	}
	return args
}

func execPassthrough(cmd []string, extra map[string]string) error {
	path, err := exec.LookPath(cmd[0])
	if err != nil {
		return err
	}
	return syscall.Exec(path, cmd, mergedEnv(extra))
}

func mergedEnv(extra map[string]string) []string {
	env := os.Environ()
	if len(extra) == 0 {
		return env
	}
	idx := make(map[string]int, len(env))
	for i, kv := range env {
		if before, _, ok := strings.Cut(kv, "="); ok {
			idx[before] = i
		}
	}
	for k, v := range extra {
		if i, ok := idx[k]; ok {
			env[i] = k + "=" + v
		} else {
			env = append(env, k+"="+v)
		}
	}
	return env
}
