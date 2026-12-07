package main

import (
	"os"
	"path/filepath"
	"runtime"

	"github.com/alvaroofernaandez/aval/internal/core/repoloc"
)

// resolveRepoWith finds the repository: --repo, $AVAL_REPO, the location that
// install recorded, then the working directory and the binary's own checkout.
// See internal/core/repoloc for the order and why explicit sources fail loudly.
// The environment is injected; the working directory and the executable still
// come from the process.
func resolveRepoWith(flagValue string, getenv func(string) string) (string, error) {
	return resolveRepoSources(flagValue, getenv, false)
}

// resolveDevRepoWith is resolveRepoWith for `aval dev`, which acts on the
// checkout you are standing in (a worktree, another clone): --repo,
// $AVAL_REPO, the working directory's checkout, then the recorded install path
// and the binary's own checkout as the fallback outside one.
func resolveDevRepoWith(flagValue string, getenv func(string) string) (string, error) {
	return resolveRepoSources(flagValue, getenv, true)
}

func resolveRepoSources(flagValue string, getenv func(string) string, preferWd bool) (string, error) {
	s := repoloc.Sources{Flag: flagValue, Env: getenv(repoloc.EnvVar), PreferWd: preferWd}
	if home, err := userHomeDir(getenv); err == nil {
		s.ConfigFile = repoloc.ConfigPath(getenv, home, runtime.GOOS)
	}
	if wd, err := os.Getwd(); err == nil {
		s.Wd = wd
	}
	if exe, err := os.Executable(); err == nil {
		s.Exe = filepath.Dir(exe)
	}
	return repoloc.Resolve(s)
}
