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

func TestLibcMatchesSqlite(t *testing.T) {
	const libc = "modernc.org/libc"
	sqliteMod := goOut(t, "list", "-m", "-f", "{{.GoMod}}", "modernc.org/sqlite")
	var mod struct {
		Require []struct{ Path, Version string }
	}
	if err := json.Unmarshal([]byte(goOut(t, "mod", "edit", "-json", sqliteMod)), &mod); err != nil {
		t.Fatal(err)
	}
	want := ""
	for _, r := range mod.Require {
		if r.Path == libc {
			want = r.Version
		}
	}
	if want == "" {
		t.Fatalf("%s does not require %s", sqliteMod, libc)
	}
	if got := goOut(t, "list", "-m", "-f", "{{.Version}}", libc); got != want {
		t.Errorf("%s is %s, but modernc.org/sqlite is built against %s; run: go get %s@%s", libc, got, want, libc, want)
	}
}
