package main

import (
	"runtime/debug"
	"testing"
)

func TestVCSStamp(t *testing.T) {
	vcs := []debug.BuildSetting{
		{Key: "vcs.revision", Value: "dca98290aa11bb22cc33dd44ee55ff6677889900"},
		{Key: "vcs.time", Value: "2026-12-08T20:00:00Z"},
		{Key: "vcs.modified", Value: "true"},
	}
	cases := []struct {
		name               string
		settings           []debug.BuildSetting
		commit, date       string
		wantCommit, wantAt string
	}{
		{"dev build reads the embedded revision", vcs, "none", "unknown", "dca98290aa11+dirty", "2026-12-08T20:00:00Z"},
		{"release ldflags win", vcs, "abc123", "2026-12-01", "abc123", "2026-12-01"},
		{"no vcs info keeps the defaults", nil, "none", "unknown", "none", "unknown"},
		{"clean tree has no dirty mark", vcs[:2], "none", "unknown", "dca98290aa11", "2026-12-08T20:00:00Z"},
	}
	for _, c := range cases {
		gotC, gotD := vcsStamp(c.settings, c.commit, c.date)
		if gotC != c.wantCommit || gotD != c.wantAt {
			t.Errorf("%s: got %q %q, want %q %q", c.name, gotC, gotD, c.wantCommit, c.wantAt)
		}
	}
}
