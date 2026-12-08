// Package appdirs resolves the base directories aval keeps its config, cache
// and state under, per system, so no caller builds them with hand-written
// separators. Each function returns the base (the parent of "aval"); the
// caller joins "aval" and the file.
//
// Rule, the same for the three: an absolute XDG_*_HOME wins on every system;
// else on Windows %APPDATA% (config) or %LocalAppData% (cache and state); else
// a dot folder under the home directory (~/.config, ~/.cache,
// ~/.local/state).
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
	return e.base("XDG_CONFIG_HOME", "APPDATA", ".config")
}

// Cache is the base of the cache directory.
func (e Env) Cache() string {
	return e.base("XDG_CACHE_HOME", "LOCALAPPDATA", ".cache")
}

// State is the base of the state directory.
func (e Env) State() string {
	return e.base("XDG_STATE_HOME", "LOCALAPPDATA", filepath.Join(".local", "state"))
}

// base is the XDG variable, else the Windows variable on Windows, else dot
// under the home directory.
func (e Env) base(xdg, windows, dot string) string {
	if x := e.Getenv(xdg); filepath.IsAbs(x) {
		return x
	}
	if e.GOOS == "windows" {
		if w := e.Getenv(windows); w != "" {
			return w
		}
	}
	return filepath.Join(e.Home, dot)
}
