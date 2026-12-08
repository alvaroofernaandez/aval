package appdirs

import (
	"path/filepath"
	"testing"
)

func TestBasesPerSystem(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	xdg := filepath.Join(t.TempDir(), "xdg")
	roaming := filepath.Join(home, "AppData", "Roaming")
	local := filepath.Join(home, "AppData", "Local")
	vars := func(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }
	dot := []string{filepath.Join(home, ".config"), filepath.Join(home, ".cache"), filepath.Join(home, ".local", "state")}
	allXDG := func(v string) map[string]string {
		return map[string]string{"XDG_CONFIG_HOME": v, "XDG_CACHE_HOME": v, "XDG_STATE_HOME": v}
	}
	appData := map[string]string{"APPDATA": roaming, "LOCALAPPDATA": local}
	both := allXDG(xdg)
	both["APPDATA"], both["LOCALAPPDATA"] = roaming, local

	tests := []struct {
		name  string
		goos  string
		env   map[string]string
		bases [3]string // config, cache, state
	}{
		{"linux default", "linux", nil, [3]string(dot)},
		{"darwin default", "darwin", nil, [3]string(dot)},
		{"darwin ignores AppData", "darwin", appData, [3]string(dot)},
		{"linux XDG", "linux", allXDG(xdg), [3]string{xdg, xdg, xdg}},
		{"a relative XDG still wins", "linux", allXDG("rel"), [3]string{"rel", "rel", "rel"}},
		{"windows AppData is for config only", "windows", appData, [3]string{roaming, dot[1], dot[2]}},
		{"windows XDG wins", "windows", both, [3]string{xdg, xdg, xdg}},
		{"windows without AppData", "windows", nil, [3]string(dot)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := Env{Getenv: vars(tt.env), Home: home, GOOS: tt.goos}
			got := [3]string{e.Config(), e.Cache(), e.State()}
			for i, kind := range []string{"config", "cache", "state"} {
				if got[i] != tt.bases[i] {
					t.Errorf("%s = %q, want %q", kind, got[i], tt.bases[i])
				}
			}
		})
	}
}
