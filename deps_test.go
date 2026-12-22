package main

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func goOut(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("go", args...).Output()
	if err != nil {
		t.Fatalf("go %s: %v", strings.Join(args, " "), err)
	}
	return strings.TrimSpace(string(out))
}

func TestModerncMatchesSqlite(t *testing.T) {
	sqliteMod := goOut(t, "list", "-m", "-f", "{{.GoMod}}", "modernc.org/sqlite")
	var mod struct {
		Require []struct{ Path, Version string }
	}
	if err := json.Unmarshal([]byte(goOut(t, "mod", "edit", "-json", sqliteMod)), &mod); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{}
	for _, r := range mod.Require {
		want[r.Path] = r.Version
	}
	for _, path := range []string{"modernc.org/libc", "modernc.org/memory"} {
		if want[path] == "" {
			t.Errorf("%s does not require %s", sqliteMod, path)
			continue
		}
		if got := goOut(t, "list", "-m", "-f", "{{.Version}}", path); got != want[path] {
			t.Errorf("%s is %s, but modernc.org/sqlite is built against %s; run: go get %s@%s", path, got, want[path], path, want[path])
		}
	}
}
