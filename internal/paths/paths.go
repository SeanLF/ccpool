package paths

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const SandboxEnv = "CCPOOL_TEST_SANDBOX"

func UserHome() (string, error) {
	if testing.Testing() && os.Getenv(SandboxEnv) == "" {
		panic("ccpool: a test resolved ~ outside the sandbox; give its package a TestMain that calls testenv.Main")
	}
	return os.UserHomeDir()
}

func Home() string { return resolve("CCPOOL_HOME", "~/.ccpool") }

func DB() string { return resolve("CCPOOL_DB", filepath.Join(Home(), "ccpool.db")) }

func History() string {
	return resolve("CCPOOL_HISTORY", filepath.Join(Home(), "rate-limit-history.jsonl"))
}

func WarmMarker() string {
	return filepath.Join(Home(), "calib.warming")
}

func PixelTerminals() string {
	return filepath.Join(Home(), "pixel-terminals")
}

func PixelMarker(tty string) string {
	return filepath.Join(Home(), "pixbar."+filepath.Base(tty)+".sent")
}

func StatuslineLog() string {
	return resolve("CCPOOL_STATUSLINE_LOG", filepath.Join(Home(), "statusline.log"))
}

func Config() string {
	return resolve("CCPOOL_CONFIG", filepath.Join(Home(), "ccpool.json"))
}

func Projects() string {
	return resolve("CCPOOL_PROJECTS", "~/.claude/projects")
}

func resolve(env, def string) string {
	v := os.Getenv(env)
	if v == "" {
		v = def
	}
	return expand(v)
}

func expand(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := UserHome(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(p, "~"))
		}
	}
	return p
}
