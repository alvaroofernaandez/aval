// Package appdirs resolves the base directories aval keeps its config, cache
// and state under, per system, so no caller builds them with hand-written
// separators. Each function returns the base (the parent of "aval"); the
// caller joins "aval" and the file.
//
// Rule, the same for the three: a set XDG_*_HOME wins on every system; else
// on Windows %APPDATA% for the config; else a dot folder under the home
// directory (~/.config, ~/.cache, ~/.local/state). Cache and state stay under
// the home directory on Windows too, where existing installs already keep them.
package appdirs

import "path/filepath"

// Env is the machine the directories are resolved for. GOOS is a field, not
// runtime.GOOS, so one test table covers every system.
type Env struct {
	Getenv func(string) string
	Home   string
	GOOS   string
}

// Config is the base of the config directory.
func (e Env) Config() string {
	if x := e.Getenv("XDG_CONFIG_HOME"); x != "" {
		return x
	}
	if e.GOOS == "windows" {
		if a := e.Getenv("APPDATA"); a != "" {
			return a
		}
	}
	return filepath.Join(e.Home, ".config")
}

// Cache is the base of the cache directory.
func (e Env) Cache() string { return e.base("XDG_CACHE_HOME", ".cache") }

// State is the base of the state directory.
func (e Env) State() string { return e.base("XDG_STATE_HOME", filepath.Join(".local", "state")) }

// base is the XDG variable when set, else dot under the home directory.
func (e Env) base(xdg, dot string) string {
	if x := e.Getenv(xdg); x != "" {
		return x
	}
	return filepath.Join(e.Home, dot)
}
