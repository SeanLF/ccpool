package main

import (
	"os"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"github.com/SeanLF/ccpool/internal/paths"
	"github.com/SeanLF/ccpool/internal/testenv"
)

func TestMain(m *testing.M) {
	testenv.Setup()
	testscript.Main(m, map[string]func(){
		"ccpool": func() { os.Exit(dispatch(os.Args[1:])) },
	})
}

func TestCLIScripts(t *testing.T) {
	testscript.Run(t, testscript.Params{
		Dir: "testdata/script",

		Setup: func(env *testscript.Env) error {
			env.Setenv(paths.SandboxEnv, env.WorkDir)
			return nil
		},
	})
}
