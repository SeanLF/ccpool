package initcmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runInit(t *testing.T, settings string, args ...string) string {
	t.Helper()
	return runInitSkills(t, "", settings, args...)
}

func runInitSkills(t *testing.T, skills, settings string, args ...string) string {
	t.Helper()
	return runInitWith(t, map[string]string{"CCPOOL_SKILLS_DIR": skills}, settings, args...)
}

func runInitWith(t *testing.T, env map[string]string, settings string, args ...string) string {
	t.Helper()
	skills := env["CCPOOL_SKILLS_DIR"]
	dir := t.TempDir()
	if skills == "" {
		skills = filepath.Join(dir, "skills")
	}
	settingsPath := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CCPOOL_SETTINGS", settingsPath)
	t.Setenv("CCPOOL_HOME", dir)
	t.Setenv("CCPOOL_DB", filepath.Join(dir, "ccpool.db"))
	t.Setenv("CCPOOL_CONFIG", filepath.Join(dir, "ccpool.json"))
	t.Setenv("CCPOOL_PROJECTS", filepath.Join(dir, "projects"))
	t.Setenv("CCPOOL_SKILLS_DIR", skills)
	t.Setenv("CCPOOL_CCUSAGE_CMD", "ccpool-no-such-cmd-zzz")
	for k, v := range env {
		if v != "" {
			t.Setenv(k, v)
		}
	}
	out, code := captureStdout(func() error { return Run(args, 1_710_000_000) })
	if code != 0 {
		t.Fatalf("Run exited %d:\n%s", code, out)
	}
	return out
}

func TestApplyReportsTheSkillAlongsideTheComposeNote(t *testing.T) {
	old := skillContent
	skillContent = []byte("---\nname: checking-usage\n---\n")
	t.Cleanup(func() { skillContent = old })
	out := runInit(t, `{"statusLine":{"command":"npx ccstatusline"},"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"/d/bin/ccpool warn"}]}],"PostToolUse":[{"hooks":[{"type":"command","command":"/d/bin/ccpool warn"}]}]}}`, "--apply")
	for _, want := range []string{"Installed the " + skillName + " skill.", "add the widget above"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestApplyKeepsTheTakeoverNoteWhileAddingHooks(t *testing.T) {
	out := runInit(t, `{"statusLine":{"command":"starship"}}`, "--apply")
	if !strings.Contains(out, "--replace-statusline") {
		t.Errorf("no takeover note in:\n%s", out)
	}
	if strings.Contains(out, "You're set up") {
		t.Errorf("claims set up while the statusLine is foreign:\n%s", out)
	}
}

func TestComposeHostWithoutHooksGetsTheWidgetLineNotATakeover(t *testing.T) {
	out := runInit(t, `{"statusLine":{"command":"npx ccstatusline"}}`, "--apply")
	if strings.Contains(out, "--replace-statusline") {
		t.Errorf("told a compose host to take over its statusLine:\n%s", out)
	}
	if !strings.Contains(out, "Add the ccstatusline widget above") {
		t.Errorf("no widget line in:\n%s", out)
	}
}

func TestFailedSkillInstallIsNotReportedAsSetUp(t *testing.T) {
	old := skillContent
	skillContent = []byte("---\nname: checking-usage\n---\n")
	t.Cleanup(func() { skillContent = old })
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	out := runInitSkills(t, blocker, `{"statusLine":{"command":"/d/bin/ccpool statusline"},"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"/d/bin/ccpool warn"}]}],"PostToolUse":[{"hooks":[{"type":"command","command":"/d/bin/ccpool warn"}]}]}}`, "--apply")
	if strings.Contains(out, "You're set up") || !strings.Contains(out, "Not finished") {
		t.Errorf("failed skill install reported as set up:\n%s", out)
	}
}

func TestFailedStepKeepsTheTakeoverNote(t *testing.T) {
	old := skillContent
	skillContent = []byte("---\nname: checking-usage\n---\n")
	t.Cleanup(func() { skillContent = old })
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	out := runInitSkills(t, blocker, `{"statusLine":{"command":"my-bar.sh"}}`, "--apply")
	failed := "Not finished: installing " + filepath.Join(blocker, skillName, "SKILL.md") + " failed."
	for _, want := range []string{"can't capture rate_limits.", failed} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if _, retry, _ := strings.Cut(out, "Not finished"); strings.Contains(retry, "--replace-statusline") {
		t.Errorf("offers the takeover as a fix for the skill:\n%s", out)
	}
}

func TestUnreadableConfigIsNotReportedAsSetUp(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "ccpool.json")
	if err := os.WriteFile(cfg, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := runInitWith(t, map[string]string{"CCPOOL_CONFIG": cfg}, `{"statusLine":{"command":"/d/bin/ccpool statusline"},"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"/d/bin/ccpool warn"}]}],"PostToolUse":[{"hooks":[{"type":"command","command":"/d/bin/ccpool warn"}]}]}}`, "--apply")
	if strings.Contains(out, "You're set up") || !strings.Contains(out, "Not finished") {
		t.Errorf("unreadable config reported as set up:\n%s", out)
	}
}

func TestUnreadableConfigWithAStatusLineNoteStillSaysNotFinished(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "ccpool.json")
	if err := os.WriteFile(cfg, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := runInitWith(t, map[string]string{"CCPOOL_CONFIG": cfg}, `{"statusLine":{"command":"npx ccstatusline"},"hooks":{"UserPromptSubmit":[{"hooks":[{"type":"command","command":"/d/bin/ccpool warn"}]}],"PostToolUse":[{"hooks":[{"type":"command","command":"/d/bin/ccpool warn"}]}]}}`)
	for _, want := range []string{"add the widget above", "Not finished"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
}

func TestUnreadableConfigOnApplyIsNotFinished(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "ccpool.json")
	if err := os.WriteFile(cfg, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := runInitWith(t, map[string]string{"CCPOOL_CONFIG": cfg}, `{"theme":"auto"}`, "--apply")
	if strings.Contains(out, "You're set up") || !strings.Contains(out, "Not finished: reading "+cfg+" failed.") {
		t.Errorf("apply with an unreadable config:\n%s", out)
	}
}

func TestDryRunWithAnUnreadableConfigOffersTheRestNow(t *testing.T) {
	cfg := filepath.Join(t.TempDir(), "ccpool.json")
	if err := os.WriteFile(cfg, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := runInitWith(t, map[string]string{"CCPOOL_CONFIG": cfg}, `{"theme":"auto"}`)
	for _, want := range []string{"can't read " + cfg, "`ccpool init --apply` applies the rest", "`ccpool config init --apply --force`"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "first.") {
		t.Errorf("tells the user to fix the config before applying:\n%s", out)
	}
}
