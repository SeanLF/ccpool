package initcmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runInit(t *testing.T, settings string, args ...string) string {
	t.Helper()
	dir := t.TempDir()
	settingsPath := filepath.Join(dir, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CCPOOL_SETTINGS", settingsPath)
	t.Setenv("CCPOOL_HOME", dir)
	t.Setenv("CCPOOL_DB", filepath.Join(dir, "ccpool.db"))
	t.Setenv("CCPOOL_CONFIG", filepath.Join(dir, "ccpool.json"))
	t.Setenv("CCPOOL_PROJECTS", filepath.Join(dir, "projects"))
	t.Setenv("CCPOOL_SKILLS_DIR", filepath.Join(dir, "skills"))
	t.Setenv("CCPOOL_CCUSAGE_CMD", "ccpool-no-such-cmd-zzz")
	out, _ := captureStdout(func() error { return Run(args, 1_710_000_000) })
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
