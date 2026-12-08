package main

import "testing"

func TestWantsHelpStopsAtSeparator(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{"--help"}, true},
		{[]string{"-h"}, true},
		{[]string{"--history"}, false},
		{[]string{"--", "echo", "--help"}, false},
		{[]string{"--help", "--", "x"}, true},
		{nil, false},
	}
	for _, c := range cases {
		if got := wantsHelp(c.args); got != c.want {
			t.Errorf("wantsHelp(%v) = %v, want %v", c.args, got, c.want)
		}
	}
}

func TestCommandHelpCoversHumanCommands(t *testing.T) {
	for _, cmd := range []string{"status", "check", "statusline", "warn", "run", "review", "rhythm", "init", "config", "prune"} {
		if _, ok := commandHelp[cmd]; !ok {
			t.Errorf("no --help entry for %q", cmd)
		}
	}
}
